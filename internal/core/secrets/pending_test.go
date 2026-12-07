package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseManifestReadsThePendingMark(t *testing.T) {
	got, err := ParseManifest("GH=github_token\nAPI=api.key # pending: deploy needs it\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{Var: "GH", Name: "github_token"}, {Var: "API", Name: "api.key", Pending: "deploy needs it"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, err := ParseManifest("API=api.key # pending:\n"); !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("a pending mark without a reason: err = %v, want ErrInvalidManifest", err)
	}
}

func TestFormatManifestRoundTripsThePendingMark(t *testing.T) {
	es := []Entry{{Var: "A", Name: "a"}, {Var: "B", Name: "b", Pending: "why"}}
	got, err := ParseManifest(FormatManifest(es))
	if err != nil || !slices.Equal(got, es) {
		t.Errorf("round trip = %v, %v; want %v", got, err, es)
	}
}

func TestChildEnvRefusesAPendingName(t *testing.T) {
	m := NewMemory()
	_ = m.Set("A", "1")
	s := RefusePending(m, []Entry{{Var: "A", Name: "A"}, {Var: "P", Name: "p.key", Pending: "why"}})
	if _, err := ChildEnv(s, []string{"A"}, nil); err != nil {
		t.Errorf("a stored name: err = %v", err)
	}
	var pe *PendingError
	if _, err := ChildEnv(s, []string{"A", "P=p.key"}, nil); !errors.As(err, &pe) || pe.Name != "p.key" {
		t.Errorf("err = %v, want *PendingError naming p.key", err)
	}
	if _, err := ExpandArgs(s, []string{"{{secret:p.key}}"}); !errors.As(err, &pe) {
		t.Errorf("placeholder: err = %v, want *PendingError", err)
	}
}

func TestRecordAddsMarksAndClears(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(ManifestPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ManifestPath(root), []byte("GH=github_token\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		name, pending string
		want          []Entry
	}{
		{"NEW", "the deploy needs it", []Entry{{Var: "GH", Name: "github_token"}, {Var: "NEW", Name: "NEW", Pending: "the deploy needs it"}}},
		{"github_token", "rotate\nit", []Entry{{Var: "GH", Name: "github_token", Pending: "rotate it"}, {Var: "NEW", Name: "NEW", Pending: "the deploy needs it"}}},
		{"NEW", "", []Entry{{Var: "GH", Name: "github_token", Pending: "rotate it"}, {Var: "NEW", Name: "NEW"}}},
	}
	for _, s := range steps {
		if err := Record(root, s.name, s.pending); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadManifest(root); err != nil || !slices.Equal(got, s.want) {
			t.Errorf("Record(%s): manifest = %v, %v; want %v", s.name, got, err, s.want)
		}
	}
	if err := Record(root, "bad name", ""); !errors.Is(err, ErrInvalidName) {
		t.Errorf("bad name: err = %v, want ErrInvalidName", err)
	}
}
