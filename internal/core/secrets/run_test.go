package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseRunsReadsRunLinesNextToEntries(t *testing.T) {
	m := "# c\nGH=github_token\nrun npm run deploy\n  run   ./scripts/release.sh  \nrun=x\n"
	runs, err := ParseRuns(m)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"npm run deploy", "./scripts/release.sh"}; !slices.Equal(runs, want) {
		t.Errorf("runs = %q, want %q", runs, want)
	}
	es, err := ParseManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	// "run=x" is an old VAR=NAME line whose variable is called run.
	if want := []Entry{{Var: "GH", Name: "github_token"}, {Var: "run", Name: "x"}}; !slices.Equal(es, want) {
		t.Errorf("entries = %v, want %v", es, want)
	}
}

func TestParseRunsRejectsAnUnsafePrefix(t *testing.T) {
	for _, line := range []string{"run ", "run make && deploy", "run echo $HOME", "run a | b", "run a > f", "run `x`"} {
		if _, err := ParseRuns(line); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("%q: err = %v, want ErrInvalidManifest", line, err)
		}
		if _, err := ParseManifest(line); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("%q: ParseManifest err = %v, want ErrInvalidManifest", line, err)
		}
	}
	if _, err := ParseRuns("run deploy\nNOEQUALS\n"); !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("a bad entry line must invalidate the runs too, err = %v", err)
	}
}

func TestLoadRunsMissingIsEmpty(t *testing.T) {
	runs, err := LoadRuns(t.TempDir())
	if err != nil || len(runs) != 0 {
		t.Errorf("got %v, %v; want empty, nil", runs, err)
	}
}

func TestRecordKeepsTheRunLines(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(ManifestPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ManifestPath(root), []byte("A=a\nrun npm run deploy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Record(root, "b", "ci"); err != nil {
		t.Fatal(err)
	}
	runs, err := LoadRuns(root)
	if err != nil || !slices.Equal(runs, []string{"npm run deploy"}) {
		t.Errorf("runs after Record = %q, %v; want [npm run deploy]", runs, err)
	}
}

func TestWrap(t *testing.T) {
	runs := []string{"npm run deploy", "./release.sh", "terraform apply"}
	cases := []struct {
		cmd, want string
	}{
		{"npm run deploy", "aval secrets exec -- npm run deploy"},
		{"npm run deploy --prod", "aval secrets exec -- npm run deploy --prod"},
		{"  npm  run\tdeploy  ", "aval secrets exec -- npm  run\tdeploy"},
		{"./release.sh v1", "aval secrets exec -- ./release.sh v1"},
		{`terraform apply -var "x=1"`, `aval secrets exec -- terraform apply -var "x=1"`},
		// word boundaries
		{"npm run deployment", ""},
		{"npm run", ""},
		{"xnpm run deploy", ""},
		{"terraform plan", ""},
		{"ls", ""},
		{"", ""},
		// already wrapped
		{"aval secrets exec -- npm run deploy", ""},
		{"aval  secrets exec API -- npm run deploy", ""},
		// shell operators and expansions are never rewritten
		{"npm run deploy; rm -rf x", ""},
		{"npm run deploy && echo ok", ""},
		{"npm run deploy || true", ""},
		{"npm run deploy | tee log", ""},
		{"npm run deploy &", ""},
		{"npm run deploy $(cat t)", ""},
		{"npm run deploy `cat t`", ""},
		{"npm run deploy $TOKEN", ""},
		{"npm run deploy > out", ""},
		{"npm run deploy < in", ""},
		{"npm run deploy\necho x", ""},
		{"FOO=1 npm run deploy", ""},
	}
	for _, c := range cases {
		got, ok := Wrap(c.cmd, runs)
		if ok != (c.want != "") || got != c.want {
			t.Errorf("Wrap(%q) = %q, %v; want %q", c.cmd, got, ok, c.want)
		}
	}
	if _, ok := Wrap("npm run deploy", nil); ok {
		t.Error("no declared command must never wrap")
	}
}
