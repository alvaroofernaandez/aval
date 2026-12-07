package diffreview

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Errors of the Store.
var (
	ErrNoComment = errors.New("diffreview: no such comment")
	ErrInvalid   = errors.New("diffreview: invalid comment")
)

// Store keeps comments on disk, one file per key (see StoreKey), written
// atomically. Its methods are safe for concurrent use.
type Store struct {
	dir string
	mu  sync.Mutex
}

// NewStore is a store under dir, created on first write.
func NewStore(dir string) *Store { return &Store{dir: dir} }

type stored struct {
	Key      string    `json:"key"`
	Comments []Comment `json:"comments"`
}

func (s *Store) file(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:16])+".json")
}

func (s *Store) load(key string) ([]Comment, error) {
	b, err := os.ReadFile(s.file(key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v stored
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	return v.Comments, nil
}

func (s *Store) save(key string, cs []Comment) error {
	if len(cs) == 0 {
		if err := os.Remove(s.file(key)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(stored{Key: key, Comments: cs})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, "*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), s.file(key)); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

// List is the comments of key, oldest first.
func (s *Store) List(key string) ([]Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cs, err := s.load(key)
	if cs == nil {
		cs = []Comment{}
	}
	return cs, err
}

// Add stores c under key and returns it with its ID and Key set. A comment
// needs a path, a side "old" or "new", a line of 1 or more and a non-blank text.
func (s *Store) Add(key string, c Comment) (Comment, error) {
	c.Text = strings.TrimSpace(c.Text)
	if c.Path == "" || (c.Side != "old" && c.Side != "new") || c.Line < 1 || c.Text == "" {
		return Comment{}, ErrInvalid
	}
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Comment{}, err
	}
	c.ID, c.Key = hex.EncodeToString(id[:]), KeyOf(c.Path, c.Side, c.Line)
	s.mu.Lock()
	defer s.mu.Unlock()
	cs, err := s.load(key)
	if err != nil {
		return Comment{}, err
	}
	return c, s.save(key, append(cs, c))
}

// Edit replaces the text of comment id.
func (s *Store) Edit(key, id, text string) (Comment, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Comment{}, ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cs, err := s.load(key)
	if err != nil {
		return Comment{}, err
	}
	i := slices.IndexFunc(cs, func(c Comment) bool { return c.ID == id })
	if i < 0 {
		return Comment{}, ErrNoComment
	}
	cs[i].Text = text
	return cs[i], s.save(key, cs)
}

// Remove deletes the comments with these ids; ErrNoComment when none exists.
func (s *Store) Remove(key string, ids ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cs, err := s.load(key)
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(slices.Clone(cs), func(c Comment) bool { return slices.Contains(ids, c.ID) })
	if len(kept) == len(cs) {
		return ErrNoComment
	}
	return s.save(key, kept)
}
