package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (g *guardRig) setLast(t *testing.T, line string) {
	t.Helper()
	if err := os.MkdirAll(g.priv, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.priv, "guard.last-deny"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGuardAllowLastNeedsATerminalAndWritesNothing(t *testing.T) {
	g := newGuardRig(t)
	g.setLast(t, "rm-outside-roots\texact\trm -rf /opt/x\n")
	if err := g.run(false, "en", "allow", "--last"); !errors.Is(err, errGuardNeedsTTY) {
		t.Errorf("err = %v, want errGuardNeedsTTY", err)
	}
	if got := g.file("guard.allow"); got != "" {
		t.Errorf("guard.allow = %q, want it untouched", got)
	}
}

func TestGuardAllowLastAllowsTheLastDeniedCommand(t *testing.T) {
	g := newGuardRig(t)
	g.setLast(t, "rm-outside-roots\texact\trm -rf /opt/x\n")
	if err := g.run(true, "en", "allow", "--last"); err != nil {
		t.Fatal(err)
	}
	if got, want := g.file("guard.allow"), "rm -rf /opt/x\n"; got != want {
		t.Errorf("guard.allow = %q, want %q", got, want)
	}
}

func TestGuardAllowLastRefusesWhatItCannotAllowAsRun(t *testing.T) {
	for name, tc := range map[string]struct {
		last string
		want error
	}{
		"redacted":  {"pipe-to-shell\tredacted\tcurl -H Authorization: Bearer *** x\n", errGuardLastRedacted},
		"no record": {"", errGuardNoLast},
		"garbage":   {"nonsense", errGuardNoLast},
	} {
		g := newGuardRig(t)
		if tc.last != "" {
			g.setLast(t, tc.last)
		}
		if err := g.run(true, "en", "allow", "--last"); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
		if got := g.file("guard.allow"); got != "" {
			t.Errorf("%s: guard.allow = %q, want nothing written", name, got)
		}
	}
}

func TestGuardWhyNamesRuleLevelAndLayerWithoutATerminal(t *testing.T) {
	g := newGuardRig(t)
	if err := g.run(false, "en", "why", "cat .env"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"secret-read", "deny", "built-in"} {
		if !strings.Contains(g.out.String(), want) {
			t.Errorf("why lacks %q:\n%s", want, g.out.String())
		}
	}
	g.setLast(t, "")
	if err := os.WriteFile(filepath.Join(g.priv, "guard.policy"), []byte("level secret-read ask\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := g.run(false, "en", "why", "cat", ".env"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"secret-read", "ask", "global"} {
		if !strings.Contains(g.out.String(), want) {
			t.Errorf("why lacks %q:\n%s", want, g.out.String())
		}
	}
	if _, err := os.Stat(filepath.Join(g.priv, "guard.allow")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("why wrote the allow-list: %v", err)
	}
}

func TestGuardWhyWithNoRuleSaysSo(t *testing.T) {
	g := newGuardRig(t)
	if err := g.run(false, "en", "why", "go test ./..."); err != nil {
		t.Fatal(err)
	}
	if g.out.Len() == 0 || strings.Contains(g.out.String(), "deny") {
		t.Errorf("why = %q, want a no-rule line", g.out.String())
	}
}
