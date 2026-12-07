package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// listOnlyStore is a keychain that only answers List: scan must never ask for
// a value.
type listOnlyStore struct {
	t     *testing.T
	names []string
}

func (s listOnlyStore) Get(name string) (string, error) {
	s.t.Errorf("scan read the value of %s", name)
	return "", nil
}
func (s listOnlyStore) Set(name, _ string) error { s.t.Errorf("scan wrote %s", name); return nil }
func (s listOnlyStore) Delete(name string) error { s.t.Errorf("scan deleted %s", name); return nil }
func (s listOnlyStore) List() ([]string, error)  { return s.names, nil }

func runScan(t *testing.T, lang string) []string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		".git/HEAD":               "ref: refs/heads/main\n",
		".aval/secrets.manifest":  "IN_MANIFEST=some_key\n",
		"main.go":                 "package main\n\nvar a = os.Getenv(\"IN_MANIFEST\")\nvar b = os.Getenv(\"IN_KEYCHAIN\")\nvar c = os.Getenv(\"JWT_SECRET\")\n",
		"web/pay.ts":              "const k = process.env.STRIPE_KEY;\n",
		".env":                    "STRIPE_KEY=sk_live_never_printed\n",
		"node_modules/x/index.js": "process.env.IN_NODE_MODULES\n",
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	env := map[string]string{"AVAL_LANG": lang}
	c := cmdIO{stdout: &out, stderr: &out, env: func(k string) string { return env[k] }}
	d := secretsDeps{dir: filepath.Join(root, "web"), store: listOnlyStore{t, []string{"IN_KEYCHAIN"}}}
	if err := runSecrets([]string{"scan"}, c, d); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "sk_live") {
		t.Fatal("scan printed a value from .env")
	}
	return strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
}

func TestSecretsScanProposesMissingVars(t *testing.T) {
	lines := runScan(t, "en")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 2 missing vars and the summary:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	want := [][]string{
		{"JWT_SECRET", "main.go:5", "aval secrets gen JWT_SECRET"},
		{"STRIPE_KEY", "web/pay.ts:1", "aval secrets request STRIPE_KEY"},
	}
	for i, w := range want {
		if !strings.HasPrefix(lines[i], w[0]+" ") || !strings.Contains(lines[i], " "+w[1]+" ") || !strings.Contains(lines[i], w[2]) {
			t.Errorf("line %d = %q, want %v", i, lines[i], w)
		}
	}
	if fields := strings.Fields(lines[2]); !slices.Contains(fields, "2") {
		t.Errorf("summary = %q, want a count of 2 provided", lines[2])
	}
}

func TestSecretsScanSpeaksSpanish(t *testing.T) {
	en, es := runScan(t, "en"), runScan(t, "es")
	if len(en) != len(es) || en[len(en)-1] == es[len(es)-1] {
		t.Errorf("summary not translated: en %q, es %q", en[len(en)-1], es[len(es)-1])
	}
}
