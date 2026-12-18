package secrets

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxScanSize is the largest file Scan reads; a bigger one is skipped.
const maxScanSize = 1 << 20

// notSecret are variables every machine sets: a project reading them needs
// nothing from the keychain.
var notSecret = map[string]bool{
	"HOME": true, "PATH": true, "PWD": true, "USER": true, "SHELL": true,
	"TMPDIR": true, "LANG": true, "TERM": true, "NODE_ENV": true, "CI": true,
}

var (
	jsEnv      = regexp.MustCompile(`process\.env\.([A-Za-z_][A-Za-z0-9_]*)`)
	goEnv      = regexp.MustCompile(`os\.(?:Getenv|LookupEnv)\(\s*"([^"]*)"`)
	exampleKey = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=`)
	// `$$` is a literal dollar in compose, so it is matched first and dropped.
	composeVar  = regexp.MustCompile(`\$\$|\$\{([A-Za-z_][A-Za-z0-9_]*)|\$([A-Za-z_][A-Za-z0-9_]*)`)
	composeFile = regexp.MustCompile(`^(docker-)?compose(\.[A-Za-z0-9_.-]+)?\.ya?ml$`)
)

// Need is an environment variable a project reads, at its first hit.
type Need struct {
	Name, Path string // Path is slash-separated, relative to the scanned root
	Line       int
}

// patternFor is the pattern that finds variables in the file name, nil for a
// file that is not a source. Only .env.example is read among env files: an
// .env holds values and is never opened.
func patternFor(name string) *regexp.Regexp {
	switch {
	case name == ".env.example":
		return exampleKey
	case composeFile.MatchString(name):
		return composeVar
	}
	switch filepath.Ext(name) {
	case ".go":
		return goEnv
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts":
		return jsEnv
	}
	return nil
}

// Scan lists, sorted by name, the environment variables the project under root
// reads, each at its first hit in walk order. It reads source files only, never
// a value: not from an .env, the keychain or the environment. It skips
// node_modules, vendor and hidden folders (.git among them), symlinks, binary
// files and files over 1 MiB.
func Scan(root string) ([]Need, error) {
	found := map[string]Need{}
	err := walk(root, func(n Need) {
		if _, seen := found[n.Name]; !seen {
			found[n.Name] = n
		}
	})
	needs := make([]Need, 0, len(found))
	for _, n := range found {
		needs = append(needs, n)
	}
	slices.SortFunc(needs, func(a, b Need) int { return strings.Compare(a.Name, b.Name) })
	return needs, err
}

// Refs is every hit Scan sees, in walk order (paths sorted, then lines).
func Refs(root string) ([]Need, error) {
	var out []Need
	err := walk(root, func(n Need) { out = append(out, n) })
	return out, err
}

// walk calls hit for each variable read in each source file under root.
func walk(root string, hit func(Need)) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (name == "node_modules" || name == "vendor" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		re := patternFor(name)
		if re == nil || !d.Type().IsRegular() {
			return nil
		}
		b, err := readSmall(p)
		if err != nil || b == nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err == nil {
			collect(hit, re, string(b), filepath.ToSlash(rel))
		}
		return err
	})
}

// collect calls hit for each variable re finds in text, the content of the
// file at rel. A pattern with two groups (compose) fills one.
func collect(hit func(Need), re *regexp.Regexp, text, rel string) {
	for i, line := range strings.Split(text, "\n") {
		for _, m := range re.FindAllStringSubmatch(line, -1) {
			v := m[1]
			if len(m) > 2 && v == "" {
				v = m[2]
			}
			if ValidName(v) && !notSecret[v] {
				hit(Need{v, rel, i + 1})
			}
		}
	}
}

// readSmall reads a text file of at most maxScanSize bytes; nil for a bigger
// or binary one.
func readSmall(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxScanSize+1))
	if err != nil || len(b) > maxScanSize || bytes.IndexByte(b, 0) >= 0 {
		return nil, err
	}
	return b, nil
}

// Missing returns the needs that neither a manifest variable nor a keychain
// name provides, and how many are provided. It takes names only.
func Missing(needs []Need, manifest []Entry, stored []string) ([]Need, int) {
	var missing []Need
	for _, n := range needs {
		if !hasVar(manifest, n.Name) && !slices.Contains(stored, n.Name) {
			missing = append(missing, n)
		}
	}
	return missing, len(needs) - len(missing)
}
