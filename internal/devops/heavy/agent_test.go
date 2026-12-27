package heavy

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"
)

func TestInstallReplacesTheRunningAgent(t *testing.T) {
	home := t.TempDir()
	var calls []string
	refuse := 2 // the old one is still leaving
	run := func(name string, a ...string) error {
		calls = append(calls, a[0])
		if a[0] == "bootstrap" && refuse > 0 {
			refuse--
			return errors.New("5: Input/output error")
		}
		return nil
	}
	if err := Install(home, "/u/b&b/aval", home+"/logs/heavy.log", 501, run, func(time.Duration) {}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(calls, " "); got != "bootout bootstrap bootstrap bootstrap" {
		t.Errorf("launchctl calls = %s", got)
	}
	b, err := os.ReadFile(AgentPath(home))
	if err != nil || !strings.Contains(string(b), "<string>/u/b&amp;b/aval</string>") || !strings.Contains(string(b), "<key>KeepAlive</key><true/>") {
		t.Errorf("plist = %s, %v", b, err)
	}
}

func TestInstallThatFailsLeavesNoPlist(t *testing.T) {
	home, boom := t.TempDir(), errors.New("refused")
	err := Install(home, "/aval", home+"/heavy.log", 501, func(string, ...string) error { return boom }, func(time.Duration) {})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(AgentPath(home)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the plist stayed, so the guard would demand the queue: %v", err)
	}
}
