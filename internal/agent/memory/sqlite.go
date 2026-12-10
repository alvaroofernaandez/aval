package memory

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure Go driver with FTS5, no cgo
)

// SQLite is the own store: SQLite with an FTS5 index, in one local file. It
// starts in-process, so a call costs milliseconds where the Engram CLI costs
// a process and a network check.
type SQLite struct {
	db  *sql.DB
	now func() time.Time // the clock of created_at; time.Now unless a test sets it
}

// schema is applied on every open; each statement is idempotent.
const schema = `
CREATE TABLE IF NOT EXISTS observations (
	id        INTEGER PRIMARY KEY,
	project   TEXT NOT NULL,
	type      TEXT NOT NULL,
	scope     TEXT NOT NULL,
	title     TEXT NOT NULL,
	content   TEXT NOT NULL,
	topic_key TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS observations_topic ON observations(project, topic_key) WHERE topic_key <> '';
CREATE INDEX IF NOT EXISTS observations_project ON observations(project, id);
CREATE VIRTUAL TABLE IF NOT EXISTS observations_fts USING fts5(title, content, content='observations', content_rowid='id');
CREATE TRIGGER IF NOT EXISTS observations_ai AFTER INSERT ON observations BEGIN
	INSERT INTO observations_fts(rowid, title, content) VALUES (new.id, new.title, new.content);
END;
CREATE TRIGGER IF NOT EXISTS observations_ad AFTER DELETE ON observations BEGIN
	INSERT INTO observations_fts(observations_fts, rowid, title, content) VALUES ('delete', old.id, old.title, old.content);
END;
CREATE TRIGGER IF NOT EXISTS observations_au AFTER UPDATE ON observations BEGIN
	INSERT INTO observations_fts(observations_fts, rowid, title, content) VALUES ('delete', old.id, old.title, old.content);
	INSERT INTO observations_fts(rowid, title, content) VALUES (new.id, new.title, new.content);
END;`

const columns = "id, project, type, scope, title, content, topic_key, created_at"

// addCreatedAt adds the column to a store written before it existed; those
// rows keep an empty created_at, which reads as a zero CreatedAt.
func addCreatedAt(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('observations') WHERE name = 'created_at'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	_, err := db.Exec(`ALTER TABLE observations ADD COLUMN created_at TEXT NOT NULL DEFAULT ''`)
	return err
}

// OpenSQLite opens the store at path, creating the file (mode 0600) and its
// directory (0700) when missing. A path that cannot be opened is ErrUnavailable.
func OpenSQLite(path string) (*SQLite, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	f.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	db.SetMaxOpenConns(1) // one writer; the pragmas below apply to the one connection
	for _, q := range []string{"PRAGMA busy_timeout = 5000", "PRAGMA journal_mode = WAL", "PRAGMA synchronous = NORMAL", schema} {
		if _, err := db.Exec(q); err != nil {
			db.Close()
			return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
	}
	if err := addCreatedAt(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return &SQLite{db: db, now: time.Now}, nil
}

// Close releases the file.
func (s *SQLite) Close() error { return s.db.Close() }

func backend(err error) error { return fmt.Errorf("%w: %v", ErrBackend, err) }

func (s *SQLite) Save(ctx context.Context, o Observation) (Observation, error) {
	if err := validate(o); err != nil {
		return Observation{}, err
	}
	o = withDefaults(o)
	var id int64
	err := s.db.QueryRowContext(ctx, `INSERT INTO observations(project, type, scope, title, content, topic_key, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(project, topic_key) WHERE topic_key <> '' DO UPDATE SET
			type = excluded.type, scope = excluded.scope, title = excluded.title, content = excluded.content
		RETURNING id`, o.Project, o.Type, o.Scope, o.Title, o.Content, o.TopicKey, s.now().UTC().Format(time.RFC3339Nano)).Scan(&id)
	if err != nil {
		return Observation{}, backend(err)
	}
	o.ID = strconv.FormatInt(id, 10)
	return o, nil
}

// ftsQuery turns free text into an FTS5 query: every word is a quoted prefix
// term, so no word is ever read as FTS5 syntax.
func ftsQuery(text string) string {
	words := strings.Fields(text)
	for i, w := range words {
		words[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"*`
	}
	return strings.Join(words, " ")
}

func (s *SQLite) Search(ctx context.Context, q Query) ([]Observation, error) {
	if strings.TrimSpace(q.Text) == "" {
		return nil, ErrEmpty
	}
	limit := q.Limit
	if limit <= 0 {
		limit = -1
	}
	return s.query(ctx, `SELECT o.id, o.project, o.type, o.scope, o.title, o.content, o.topic_key, o.created_at
		FROM observations_fts f JOIN observations o ON o.id = f.rowid
		WHERE observations_fts MATCH ? AND (? = '' OR o.project = ?) AND (? = '' OR o.type = ?)
		ORDER BY o.id DESC LIMIT ?`, ftsQuery(q.Text), q.Project, q.Project, q.Type, q.Type, limit)
}

func (s *SQLite) query(ctx context.Context, q string, args ...any) ([]Observation, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, backend(err)
	}
	defer rows.Close()
	var out []Observation
	for rows.Next() {
		var o Observation
		var id int64
		var created string
		if err := rows.Scan(&id, &o.Project, &o.Type, &o.Scope, &o.Title, &o.Content, &o.TopicKey, &created); err != nil {
			return nil, backend(err)
		}
		o.CreatedAt, _ = time.Parse(time.RFC3339Nano, created) // empty before created_at existed: zero
		o.ID = strconv.FormatInt(id, 10)
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, backend(err)
	}
	return out, nil
}

// contextSize is how many recent observations Context lists.
const contextSize = 20

func (s *SQLite) Context(ctx context.Context, project string) (string, error) {
	recent, err := s.query(ctx, `SELECT `+columns+` FROM observations WHERE ? = '' OR project = ? ORDER BY id DESC LIMIT ?`,
		project, project, contextSize)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, o := range recent {
		fmt.Fprintf(&b, "- [%s] %s: %s\n", o.Type, o.Title, o.Content)
	}
	return b.String(), nil
}

func (s *SQLite) SessionSummary(ctx context.Context, project, summary string) (Observation, error) {
	return s.Save(ctx, Observation{Project: project, Type: TypeSummary, Title: "Session summary", Content: summary})
}

func (s *SQLite) Export(ctx context.Context, project string) ([]Observation, error) {
	return s.query(ctx, `SELECT `+columns+` FROM observations WHERE ? = '' OR project = ? ORDER BY id`, project, project)
}
