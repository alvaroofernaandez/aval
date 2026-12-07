// Package secrets keeps tokens in the operating system keychain behind a Store
// port. A value is never printed, logged or put in an error: callers name a
// secret by NAME only.
package secrets

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

var (
	// ErrNotFound: no secret with that name.
	ErrNotFound = errors.New("secret not found")
	// ErrInvalidName: the name is empty or has characters outside [A-Za-z0-9_.-].
	ErrInvalidName = errors.New("invalid secret name")
	// ErrUnavailable: the keychain cannot be reached; there is no plaintext fallback.
	ErrUnavailable = errors.New("keychain unavailable")
)

// Store is the port every adapter implements.
type Store interface {
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
	List() ([]string, error)
}

// ValidName reports whether name is a legal secret name: letters, digits, '_',
// '.' and '-', not starting with '-'. It is also a legal environment variable
// name for the names aval itself generates.
func ValidName(name string) bool {
	if name == "" || name[0] == '-' {
		return false
	}
	for _, r := range name {
		ok := r == '_' || r == '.' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !ok {
			return false
		}
	}
	return true
}

// Memory is an in-process Store for tests.
type Memory struct {
	mu sync.Mutex
	m  map[string]string
}

// NewMemory returns an empty Memory store.
func NewMemory() *Memory { return &Memory{m: map[string]string{}} }

func (s *Memory) Get(name string) (string, error) {
	if !ValidName(name) {
		return "", ErrInvalidName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[name]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (s *Memory) Set(name, value string) error {
	if !ValidName(name) {
		return ErrInvalidName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[name] = value
	return nil
}

func (s *Memory) Delete(name string) error {
	if !ValidName(name) {
		return ErrInvalidName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[name]; !ok {
		return ErrNotFound
	}
	delete(s.m, name)
	return nil
}

func (s *Memory) List() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.m)), nil
}

// ChildEnv returns base plus NAME=value for every name (or ENVVAR=NAME to inject
// the secret NAME under another variable), read from s. base is
// not modified; the value lives only in the returned slice.
func ChildEnv(s Store, names []string, base []string) ([]string, error) {
	env := slices.Clone(base)
	for _, n := range names {
		envVar, secret := n, n
		if k, v, ok := strings.Cut(n, "="); ok {
			envVar, secret = k, v
			if !ValidName(envVar) {
				return nil, ErrInvalidName
			}
		}
		v, err := s.Get(secret)
		if err != nil {
			return nil, err
		}
		env = append(env, envVar+"="+v)
	}
	return env, nil
}

var placeholder = regexp.MustCompile(`\{\{secret:([^}]*)\}\}`)

// Placeholder is the text a config holds in place of a secret inside an
// argument; ExpandArgs swaps it for the value at launch.
func Placeholder(name string) string { return "{{secret:" + name + "}}" }

// ExpandArgs returns argv with every {{secret:NAME}} replaced by the value of
// NAME read from s. An unknown NAME is an error (ErrNotFound), never an empty
// substitution.
func ExpandArgs(s Store, argv []string) ([]string, error) {
	out := make([]string, len(argv))
	for i, a := range argv {
		var err error
		out[i] = placeholder.ReplaceAllStringFunc(a, func(m string) string {
			v, gerr := s.Get(placeholder.FindStringSubmatch(m)[1])
			if err == nil {
				err = gerr
			}
			return v
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

var filePlaceholder = regexp.MustCompile(`\{\{secret-file:([^}]*)\}\}`)

// FilePlaceholder is the text an argument holds in place of the path of a file
// with a secret in it; ExpandFiles creates the file at launch.
func FilePlaceholder(name string) string { return "{{secret-file:" + name + "}}" }

// ExpandFiles returns argv with every {{secret-file:NAME}} replaced by the path
// of a file that holds the value of NAME, for tools that want a path (a
// certificate, a key). The files are mode 0600 in a fresh 0700 directory under
// the OS temp dir, one per NAME. The caller must call cleanup, which is never
// nil and safe to call twice, once the child has exited; on an error nothing
// is left behind. An unknown NAME is ErrNotFound.
func ExpandFiles(s Store, argv []string) (out []string, cleanup func(), err error) {
	var dir string
	cleanup = func() {
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}
	paths := map[string]string{}
	out = make([]string, len(argv))
	for i, a := range argv {
		out[i] = filePlaceholder.ReplaceAllStringFunc(a, func(m string) string {
			name := filePlaceholder.FindStringSubmatch(m)[1]
			if p, ok := paths[name]; ok || err != nil {
				return p
			}
			var p string
			if p, err = writeSecretFile(s, name, len(paths), &dir); err == nil {
				paths[name] = p
			}
			return p
		})
		if err != nil {
			cleanup()
			return nil, func() {}, err
		}
	}
	return out, cleanup, nil
}

// writeSecretFile stores the value of name in dir, which it creates on first
// use, and returns the path. n makes the file name unique.
func writeSecretFile(s Store, name string, n int, dir *string) (string, error) {
	v, err := s.Get(name)
	if err != nil {
		return "", err
	}
	if *dir == "" {
		if *dir, err = os.MkdirTemp("", "aval-secret-"); err != nil {
			return "", err
		}
	}
	p := filepath.Join(*dir, "secret-"+strconv.Itoa(n))
	return p, os.WriteFile(p, []byte(v), 0o600)
}
