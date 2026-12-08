package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// contract-v1.config is today's config format, pinned (docs/contract.md,
// "Config"). Never regenerate it to make a test pass: a failure here means a
// file an earlier aval wrote no longer reads the same, which needs the
// deprecation policy first.
const contractFixture = "testdata/contract-v1.config"

func TestContractV1KeysAreTheDocumentedSet(t *testing.T) {
	want := []string{"repo", "theme", "background", "glyphs", "motion", "update_check", "language"}
	if got := Keys(); !slices.Equal(got, want) {
		t.Errorf("Keys() = %v, want %v: a removed or renamed key breaks the contract", got, want)
	}
	for _, k := range append(want, "usage.billing", "usage.budget.headless.7d") {
		if !Known(k) {
			t.Errorf("Known(%q) = false", k)
		}
	}
}

func TestContractV1FileStillLoadsWithoutWarnings(t *testing.T) {
	f, warns, err := Load(contractFixture)
	if err != nil || len(warns) != 0 {
		t.Fatalf("err=%v warns=%v, want a clean load", err, warns)
	}
	for k, want := range map[string]string{
		"repo": "/srv/aval", "theme": "tokyo-night", "background": "dark", "glyphs": "ascii",
		"motion": "off", "update_check": "off", "language": "es", "usage.billing": "api",
	} {
		if got, ok := f.Get(k); !ok || got != want {
			t.Errorf("Get(%s) = %q, %v, want %q", k, got, ok, want)
		}
	}
	if got := f.Prefixed("usage.budget."); len(got) != 2 || got["usage.budget.headless.7d"] != "50%" || got["usage.budget.daemon.5h"] != "$4.5" {
		t.Errorf("budgets = %v", got)
	}
	if u := f.Unknown(); !slices.Equal(u, []string{"future_key"}) {
		t.Errorf("Unknown() = %v, want only future_key (tolerant read)", u)
	}
}

func TestContractV1PrecedenceAndWritePreserveTheFile(t *testing.T) {
	f, _, err := Load(contractFixture)
	if err != nil {
		t.Fatal(err)
	}
	if v, s := f.Resolve("theme", map[string]string{"theme": "mono"}, env(map[string]string{"AVAL_THEME": "nord"})); v != "mono" || s.String() != "flag" {
		t.Errorf("flag over env: %q %s", v, s)
	}
	if v, s := f.Resolve("theme", nil, env(map[string]string{"AVAL_THEME": "nord"})); v != "nord" || s.String() != "env" {
		t.Errorf("env over file: %q %s", v, s)
	}
	if v, s := f.Resolve("theme", nil, env(nil)); v != "tokyo-night" || !strings.HasPrefix(s.String(), "file:") {
		t.Errorf("file over default: %q %s", v, s)
	}
	raw, err := os.ReadFile(contractFixture)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "aval", "config")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Set(p, "glyphs", "unicode"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(raw), "glyphs = ascii", "glyphs = unicode", 1)
	if got := read(t, p); got != want {
		t.Errorf("Set changed more than its line:\n got %q\nwant %q", got, want)
	}
}
