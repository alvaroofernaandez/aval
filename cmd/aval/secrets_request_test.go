package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

func TestSecretsRequestWritesAPendingEntryAndANotice(t *testing.T) {
	r := newManifestRig(t)
	if err := r.run("request", "DEPLOY_KEY", "the deploy step needs it"); err != nil {
		t.Fatal(err)
	}
	es, err := secrets.LoadManifest(r.root)
	if want := []secrets.Entry{{Var: "DEPLOY_KEY", Name: "DEPLOY_KEY", Pending: "the deploy step needs it"}}; err != nil || !slices.Equal(es, want) {
		t.Errorf("manifest = %v, %v; want %v", es, err, want)
	}
	if names, _ := r.store.List(); len(names) != 0 {
		t.Errorf("request stored %d values, want none", len(names))
	}
	if lines := strings.Split(strings.TrimSuffix(r.errb.String(), "\n"), "\n"); len(lines) != 1 || !strings.Contains(lines[0], "DEPLOY_KEY") {
		t.Errorf("notice: %d lines, names the secret = %v; want one line naming it", len(lines), strings.Contains(r.errb.String(), "DEPLOY_KEY"))
	}
	if r.out.Len() != 0 {
		t.Errorf("request wrote %d bytes to stdout", r.out.Len())
	}
}

func TestSecretsSetClearsThePendingMark(t *testing.T) {
	r := newManifestRig(t)
	r.writeManifest(t, "GH=gh.token # pending: the release needs it\nOTHER=other # pending: later\n")
	if err := r.run("set", "gh.token"); err != nil {
		t.Fatal(err)
	}
	es, err := secrets.LoadManifest(r.root)
	if want := []secrets.Entry{{Var: "GH", Name: "gh.token"}, {Var: "OTHER", Name: "other", Pending: "later"}}; err != nil || !slices.Equal(es, want) {
		t.Errorf("manifest = %v, %v; want %v", es, err, want)
	}
	if err := r.run("set", "unlisted"); err != nil {
		t.Fatal(err)
	}
	if es2, _ := secrets.LoadManifest(r.root); len(es2) != 2 {
		t.Errorf("set of a name not in the manifest changed it: %d entries, want 2", len(es2))
	}
}

func TestSecretsRequestUsageErrors(t *testing.T) {
	for _, args := range [][]string{{"request"}, {"request", "A"}, {"request", "A", " "}, {"request", "bad name", "why"}, {"request", "A", "why", "extra"}} {
		var u *usageError
		if err := newManifestRig(t).run(args...); !errors.As(err, &u) {
			t.Errorf("%q: err = %v, want a usage error", args, err)
		}
	}
}

func TestSecretsExecRefusesAPendingSecret(t *testing.T) {
	for _, names := range [][]string{nil, {"GH=gh.token"}} {
		r := newManifestRig(t)
		_ = r.store.Set("OK", sentinel)
		r.writeManifest(t, "OK=OK\nGH=gh.token # pending: the release needs it\n")
		args := append(append([]string{"exec"}, names...), "--", "echo")
		var pe *secrets.PendingError
		if err := r.run(args...); !errors.As(err, &pe) || pe.Name != "gh.token" || r.execArgv != nil {
			t.Errorf("%v: err = %v, exec ran = %v; want *PendingError naming gh.token and no exec", names, err, r.execArgv != nil)
		}
	}
}
