package secrets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrInvalidManifest: a manifest line is not VAR=NAME or names an illegal VAR or NAME.
var ErrInvalidManifest = errors.New("invalid secrets manifest")

// Entry maps an environment variable to the keychain secret that fills it.
type Entry struct{ Var, Name string }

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

// ParseManifest reads the line format: VAR=NAME, `#` comments, blank lines.
func ParseManifest(s string) ([]Entry, error) {
	var es []Entry
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		v, n, ok := strings.Cut(line, "=")
		v, n = strings.TrimSpace(v), strings.TrimSpace(n)
		if !ok || !ValidName(v) || !ValidName(n) {
			return nil, ErrInvalidManifest
		}
		es = append(es, Entry{v, n})
	}
	return es, nil
}

// FormatManifest renders entries, names only, never a value.
func FormatManifest(es []Entry) string {
	var b strings.Builder
	b.WriteString("# aval secrets manifest: ENV_VAR=KEYCHAIN_NAME. Names only, never values.\n")
	for _, e := range es {
		fmt.Fprintf(&b, "%s=%s\n", e.Var, e.Name)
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
		imported = append(imported, Entry{p.key, p.key})
	}
	merged := existing[:0:0]
	for _, e := range existing {
		if !hasVar(imported, e.Var) {
			merged = append(merged, e)
		}
	}
	merged = append(merged, imported...)

	man := ManifestPath(root)
	if err := os.MkdirAll(filepath.Dir(man), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(man, []byte(FormatManifest(merged)), 0o644); err != nil {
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
