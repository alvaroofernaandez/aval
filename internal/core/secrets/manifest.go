package secrets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ErrInvalidManifest: a manifest line is not VAR=NAME or names an illegal VAR or NAME.
var ErrInvalidManifest = errors.New("invalid secrets manifest")

// Entry maps an environment variable to the keychain secret that fills it.
// Pending holds why the secret was requested while it has no value yet. Env
// is dev or prod for an entry of that environment only; "" is every one.
type Entry struct{ Var, Name, Pending, Env string }

// ProjectRoot is the folder holding .git found by walking up from dir with
// stats only; dir itself when there is none.
func ProjectRoot(dir string) string {
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return dir
		}
		d = parent
	}
}

// ManifestPath is where the project manifest lives under root.
func ManifestPath(root string) string {
	return filepath.Join(root, ".aval", "secrets.manifest")
}

// pendingMark follows NAME on the line of a requested secret, then the reason.
const pendingMark = "# pending:"

// ParseManifest reads the line format: VAR=NAME, `#` comments, blank lines.
// A requested secret's line ends with `# pending: <why>`. A `dev:` or `prod:`
// prefix limits an entry to that environment. `run <prefix>` lines declare
// commands (ParseRuns) and are not entries.
func ParseManifest(s string) ([]Entry, error) {
	es, _, err := parseManifest(s)
	return es, err
}

func parseManifest(s string) ([]Entry, []string, error) {
	var es []Entry
	var runs []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		env := ""
		for _, e := range Envs {
			if rest, ok := strings.CutPrefix(line, e+":"); ok {
				env, line = e, strings.TrimSpace(rest)
				break
			}
		}
		if p, ok := runPrefix(line); ok {
			if p == "" || env != "" || strings.ContainsAny(p, shellSyntax) {
				return nil, nil, ErrInvalidManifest
			}
			runs = append(runs, p)
			continue
		}
		v, n, ok := strings.Cut(line, "=")
		n, why, pending := strings.Cut(n, pendingMark)
		v, n, why = strings.TrimSpace(v), strings.TrimSpace(n), strings.TrimSpace(why)
		if !ok || !ValidName(v) || !ValidName(n) || pending && why == "" {
			return nil, nil, ErrInvalidManifest
		}
		es = append(es, Entry{Var: v, Name: n, Pending: why, Env: env})
	}
	return es, runs, nil
}

// FormatManifest renders entries, names only, never a value.
func FormatManifest(es []Entry) string {
	var b strings.Builder
	b.WriteString("# aval secrets manifest: ENV_VAR=KEYCHAIN_NAME. Names only, never values.\n")
	for _, e := range es {
		if e.Env != "" {
			b.WriteString(e.Env + ": ")
		}
		fmt.Fprintf(&b, "%s=%s", e.Var, e.Name)
		if e.Pending != "" {
			fmt.Fprintf(&b, " %s %s", pendingMark, e.Pending)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// LoadManifest reads the manifest of root; a missing file is an empty manifest.
func LoadManifest(root string) ([]Entry, error) {
	b, err := os.ReadFile(ManifestPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseManifest(string(b))
}

// Exprs returns the entries as the VAR=NAME expressions ChildEnv takes.
func Exprs(es []Entry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Var + "=" + e.Name
	}
	return out
}

type envLine struct{ key, value string }

// parseEnv reads KEY=VALUE lines, with an optional `export `, one pair of
// surrounding quotes and `#` comments. Anything else is skipped.
func parseEnv(s string) []envLine {
	var out []envLine
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out = append(out, envLine{strings.TrimSpace(k), v})
	}
	return out
}

// ImportEnv moves the values of the .env file at envPath into s, merges their
// names into the manifest of root, saves a copy with every value replaced by
// <keychain:NAME> under backupDir (mode 0600), then removes the .env. A value
// is never returned, printed or written to the manifest. An invalid key
// changes nothing.
func ImportEnv(s Store, root, envPath, backupDir string) ([]Entry, error) {
	src, err := os.ReadFile(envPath)
	if err != nil {
		return nil, err
	}
	pairs := parseEnv(string(src))
	for _, p := range pairs {
		if !ValidName(p.key) {
			return nil, ErrInvalidName
		}
	}
	existing, err := LoadManifest(root)
	if err != nil {
		return nil, err
	}
	var imported []Entry
	for _, p := range pairs {
		if err := s.Set(p.key, p.value); err != nil {
			return nil, err
		}
		imported = append(imported, Entry{Var: p.key, Name: p.key})
	}
	merged := existing[:0:0]
	for _, e := range existing {
		if e.Env != "" || !hasVar(imported, e.Var) {
			merged = append(merged, e)
		}
	}
	merged = append(merged, imported...)

	if err := saveManifest(root, merged); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return nil, err
	}
	redacted := redactEnv(pairs)
	if err := os.WriteFile(filepath.Join(backupDir, filepath.Base(envPath)), []byte(redacted), 0o600); err != nil {
		return nil, err
	}
	return merged, os.Remove(envPath)
}

// saveManifest writes es and keeps the run lines the file already declares.
func saveManifest(root string, es []Entry) error {
	runs, err := LoadRuns(root)
	if err != nil {
		return err
	}
	man := ManifestPath(root)
	if err := os.MkdirAll(filepath.Dir(man), 0o755); err != nil {
		return err
	}
	text := FormatManifest(es)
	for _, r := range runs {
		text += "run " + r + "\n"
	}
	return os.WriteFile(man, []byte(text), 0o644)
}

func hasVar(es []Entry, v string) bool {
	for _, e := range es {
		if e.Var == v {
			return true
		}
	}
	return false
}

// redactEnv lists each imported key as KEY=<keychain:KEY>; comments are dropped.
func redactEnv(pairs []envLine) string {
	var b strings.Builder
	for _, p := range pairs {
		fmt.Fprintf(&b, "%s=<keychain:%s>\n", p.key, p.key)
	}
	return b.String()
}

// PendingError: the secret was requested (aval secrets request) and has no
// value yet. It names the secret, never a value.
type PendingError struct{ Name string }

func (e *PendingError) Error() string { return "secret " + e.Name + " is pending: it has no value yet" }

// RefusePending returns s with Get refusing every name es marks pending, so
// ChildEnv and the placeholder expansions fail with a *PendingError.
func RefusePending(s Store, es []Entry) Store {
	p := pendingStore{Store: s, pending: map[string]bool{}}
	for _, e := range es {
		p.pending[e.Name] = e.Pending != ""
	}
	return p
}

type pendingStore struct {
	Store
	pending map[string]bool
}

func (s pendingStore) Get(name string) (string, error) {
	if s.pending[name] {
		return "", &PendingError{Name: name}
	}
	return s.Store.Get(name)
}

// Record adds name to the manifest of root as NAME=NAME, or updates the entry
// that already names it. A non-empty pending marks it requested with that
// reason; an empty one clears the mark.
func Record(root, name, pending string) error {
	if !ValidName(name) {
		return ErrInvalidName
	}
	es, err := LoadManifest(root)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(es, func(e Entry) bool { return e.Name == name })
	if i < 0 {
		es, i = append(es, Entry{Var: name, Name: name}), len(es)
	}
	es[i].Pending = strings.Join(strings.Fields(pending), " ") // one line
	return saveManifest(root, es)
}
