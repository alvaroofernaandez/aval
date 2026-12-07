package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/agent/guard"
)

type guardRig struct {
	home, priv string
	out        bytes.Buffer
}

func newGuardRig(t *testing.T) *guardRig {
	t.Helper()
	home := t.TempDir()
	return &guardRig{home: home, priv: filepath.Join(home, "private")}
}

func (g *guardRig) run(tty bool, lang string, args ...string) error {
	g.out.Reset()
	env := map[string]string{"HOME": g.home, "USERPROFILE": g.home, "AVAL_PRIVATE_DIR": g.priv, "AVAL_LANG": lang}
	c := cmdIO{stdin: strings.NewReader(""), stdout: &g.out, stderr: &g.out, env: envMap(env)}
	return runGuardCmd(args, uiFlags{}, c, guardDeps{isTTY: func() bool { return tty }})
}

func (g *guardRig) file(name string) string {
	b, _ := os.ReadFile(filepath.Join(g.priv, name))
	return string(b)
}

func TestGuardWritesNeedATerminalAndWriteNothing(t *testing.T) {
	for _, args := range [][]string{
		{"level", "docker-prune", "ask"}, {"protect", "~/.kube"}, {"allow", "rm -rf /opt/x"},
	} {
		g := newGuardRig(t)
		if err := g.run(false, "en", args...); !errors.Is(err, errGuardNeedsTTY) {
			t.Errorf("%v: err = %v, want errGuardNeedsTTY", args, err)
		}
		if _, err := os.Stat(g.priv); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%v: the private folder was created without a terminal: %v", args, err)
		}
	}
}

func TestGuardWritesOnATerminal(t *testing.T) {
	g := newGuardRig(t)
	for _, args := range [][]string{
		{"level", "docker-prune", "ask"}, {"protect", "~/.kube"}, {"allow", "rm", "-rf", "/opt/x"}, {"level", "docker-prune", "allow"},
	} {
		if err := g.run(true, "en", args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if got, want := g.file("guard.policy"), "level docker-prune allow\nprotect ~/.kube\n"; got != want {
		t.Errorf("guard.policy = %q, want %q", got, want)
	}
	if got, want := g.file("guard.allow"), "rm -rf /opt/x\n"; got != want {
		t.Errorf("guard.allow = %q, want %q", got, want)
	}
	if _, err := guard.ParsePolicy(g.file("guard.policy"), g.home, ""); err != nil {
		t.Errorf("the guard cannot read what the CLI wrote: %v", err)
	}
	entries, _ := os.ReadDir(g.priv)
	for _, e := range entries {
		if strings.Contains(e.Name(), "tmp") {
			t.Errorf("a temp file was left behind: %s", e.Name())
		}
	}
}

func TestGuardRejectsBadInputWithoutWriting(t *testing.T) {
	g := newGuardRig(t)
	var u *usageError
	for _, args := range [][]string{{}, {"nope"}, {"level", "docker-prune"}, {"level", "x", "ask"}, {"protect"}, {"allow"}, {"list", "extra"}} {
		err := g.run(true, "en", args...)
		if !errors.As(err, &u) && !errors.Is(err, guard.ErrPolicy) {
			t.Errorf("%v: err = %v, want a usage or policy error", args, err)
		}
	}
	if _, err := os.Stat(g.priv); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a rejected command wrote: %v", err)
	}
}

func TestGuardListIsReadOnlyAndNeedsNoTerminal(t *testing.T) {
	g := newGuardRig(t)
	if err := os.MkdirAll(g.priv, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.priv, "guard.policy"), []byte("level docker-prune ask\nprotect ~/.kube\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.priv, "guard.allow"), []byte("rm -rf /opt/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := g.run(false, "en", "list"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"docker-prune", "ask", "secret-read", "deny", "~/.kube", "rm -rf /opt/x"} {
		if !strings.Contains(g.out.String(), want) {
			t.Errorf("list lacks %q:\n%s", want, g.out.String())
		}
	}
}

func TestGuardOutputIsTranslated(t *testing.T) {
	en, es := newGuardRig(t), newGuardRig(t)
	if err := en.run(true, "en", "level", "docker-prune", "ask"); err != nil {
		t.Fatal(err)
	}
	if err := es.run(true, "es", "level", "docker-prune", "ask"); err != nil {
		t.Fatal(err)
	}
	if en.out.String() == es.out.String() || en.out.Len() == 0 || es.out.Len() == 0 {
		t.Errorf("en = %q, es = %q: the two languages must differ", en.out.String(), es.out.String())
	}
}

func TestGuardPresetNeedsATerminalAndWritesNothing(t *testing.T) {
	g := newGuardRig(t)
	if err := g.run(false, "en", "preset", "relaxed"); !errors.Is(err, errGuardNeedsTTY) {
		t.Errorf("err = %v, want errGuardNeedsTTY", err)
	}
	if _, err := os.Stat(g.priv); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the private folder was created without a terminal: %v", err)
	}
}

func TestGuardPresetWritesEveryLevelAndKeepsTheRest(t *testing.T) {
	g := newGuardRig(t)
	for _, args := range [][]string{{"protect", "~/.kube"}, {"preset", "relaxed"}} {
		if err := g.run(true, "en", args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	p, err := guard.ParsePolicy(g.file("guard.policy"), g.home, "")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := guard.PresetLevels("relaxed")
	for r, lv := range want {
		if p.Levels[r] != lv {
			t.Errorf("%s = %q, want %q", r, p.Levels[r], lv)
		}
	}
	if len(p.Paths) != 1 {
		t.Errorf("the protected path was lost: %v", p.Paths)
	}
}

func TestGuardPresetRejectsAnUnknownNameWithoutWriting(t *testing.T) {
	g := newGuardRig(t)
	if err := g.run(true, "en", "preset", "nope"); !errors.Is(err, guard.ErrPreset) {
		t.Errorf("err = %v, want ErrPreset", err)
	}
	var u *usageError
	if err := g.run(true, "en", "preset"); !errors.As(err, &u) {
		t.Errorf("no name: err = %v, want a usage error", err)
	}
	if _, err := os.Stat(g.priv); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a rejected preset wrote: %v", err)
	}
}

func TestGuardNeedsTerminalMessageIsTranslated(t *testing.T) {
	g := newGuardRig(t)
	var en, es localizedError
	if !errors.As(g.run(false, "en", "allow", "x"), &en) || !errors.As(g.run(false, "es", "allow", "x"), &es) {
		t.Fatal("the refusal must be a localizedError")
	}
	if en.text == es.text || en.text == "" {
		t.Errorf("en = %q, es = %q: the two languages must differ", en.text, es.text)
	}
}
