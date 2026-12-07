package secrets

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanFindsEachSource(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"web/app.ts":         "const k = process.env.STRIPE_KEY;\nconst h = process.env.HOME;\n",
		"a.js":               "\nfetch(process.env.STRIPE_KEY)\n",
		"main.go":            "package main\n\nvar db = os.Getenv(\"DATABASE_URL\")\nvar _, ok = os.LookupEnv(\"JWT_SECRET\")\n",
		".env.example":       "API_TOKEN=changeme\n# COMMENTED=x\nexport REDIS_URL=\n",
		"docker-compose.yml": "image: app:${IMAGE_TAG:-latest}\nenvironment:\n  - PG=$PG_PASSWORD\n  - LIT=$$NOT_A_VAR\n  - P=$PATH\n",
	})
	got, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Need{
		{"API_TOKEN", ".env.example", 1},
		{"DATABASE_URL", "main.go", 3},
		{"IMAGE_TAG", "docker-compose.yml", 1},
		{"JWT_SECRET", "main.go", 4},
		{"PG_PASSWORD", "docker-compose.yml", 3},
		{"REDIS_URL", ".env.example", 3},
		{"STRIPE_KEY", "a.js", 2},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Scan =\n  %v\nwant\n  %v", got, want)
	}
}

// Only source files are read: an .env with values, vendored and hidden
// folders, oversized and binary files and links out of the root never count.
func TestScanSkips(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeFixture(t, root, map[string]string{
		".env":                    "IN_DOTENV=v\n",
		".env.local":              "IN_DOTENV_LOCAL=v\n",
		"node_modules/x/index.js": "process.env.IN_NODE_MODULES\n",
		"vendor/y/y.go":           "os.Getenv(\"IN_VENDOR\")\n",
		".git/hooks/h.js":         "process.env.IN_GIT\n",
		".cache/c.js":             "process.env.IN_HIDDEN\n",
		"big.js":                  "process.env.IN_BIG\n" + strings.Repeat("x", maxScanSize),
		"bin.js":                  "process.env.IN_BINARY\x00\n",
		"keep.js":                 "process.env.KEPT\n",
	})
	writeFixture(t, outside, map[string]string{"o.js": "process.env.IN_OUTSIDE\n"})
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Logf("no directory symlink on this system: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "o.js"), filepath.Join(root, "linked.js")); err != nil {
		t.Logf("no file symlink on this system: %v", err)
	}
	got, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Need{{"KEPT", "keep.js", 1}}; !slices.Equal(got, want) {
		t.Errorf("Scan = %v, want %v", got, want)
	}
}

func TestMissing(t *testing.T) {
	needs := []Need{{"A", "a.go", 1}, {"B", "b.go", 1}, {"C", "c.go", 1}}
	got, provided := Missing(needs, []Entry{{Var: "A", Name: "a_key"}}, []string{"B", "OTHER"})
	if want := []Need{{"C", "c.go", 1}}; !slices.Equal(got, want) || provided != 2 {
		t.Errorf("Missing = %v, %d; want %v, 2", got, provided, want)
	}
}
