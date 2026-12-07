package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The limit is the relay's hard threshold for the Codex default window
// (60% of 258400), marked so aval can tell it from the user's own.
const codexLimitLine = "model_auto_compact_token_limit = 155040 # aval-relay\n"

func codexConfig(t *testing.T, home string) string {
	t.Helper()
	return readHome(t, home, ".codex/config.toml")
}

func syncOnce(t *testing.T, repo, home string) {
	t.Helper()
	var out bytes.Buffer
	if err := runSync(repo, home, nil, false, &out, englishTr); err != nil {
		t.Fatalf("sync: %v\n%s", err, out.String())
	}
}

func TestSync_CodexEarlyTrigger_WrittenWhileRelayIsOn(t *testing.T) {
	repo, home := fakeMachine(t)
	mkdirHome(t, home, ".codex")
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, ".codex", "config.toml")); err != nil {
		t.Fatalf("enable did not write the limit: %v", err)
	}
	syncOnce(t, repo, home)
	if got := codexConfig(t, home); got != codexLimitLine {
		t.Errorf("config.toml after sync = %q, want %q", got, codexLimitLine)
	}
}

func TestSync_CodexEarlyTrigger_IdempotentAndKeepsUserKeys(t *testing.T) {
	repo, home := fakeMachine(t)
	mkdirHome(t, home, ".codex")
	user := "model = \"gpt\"\n[mcp_servers.a]\ncommand = \"c\"\n"
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(user), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	syncOnce(t, repo, home)
	first := codexConfig(t, home)
	syncOnce(t, repo, home)
	if second := codexConfig(t, home); second != first || first != codexLimitLine+user {
		t.Errorf("two syncs: %q then %q; want identical %q", first, second, codexLimitLine+user)
	}
}

func TestSync_CodexEarlyTrigger_NotWrittenWhileRelayIsOff(t *testing.T) {
	repo, home := fakeMachine(t)
	mkdirHome(t, home, ".codex")
	syncOnce(t, repo, home)
	if got := codexConfig(t, home); got != "" {
		t.Errorf("config.toml with the relay off = %q, want none", got)
	}
}

func TestSync_CodexEarlyTrigger_RelayOffRemovesOnlyOurs(t *testing.T) {
	repo, home := fakeMachine(t)
	mkdirHome(t, home, ".codex")
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("model = \"gpt\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	if err := relayCmd(home, nil, "disable"); err != nil {
		t.Fatal(err)
	}
	syncOnce(t, repo, home)
	if got := codexConfig(t, home); got != "model = \"gpt\"\n" {
		t.Errorf("config.toml after disable = %q, want the user's line only", got)
	}
}

func TestSync_CodexEarlyTrigger_NeverClobbersTheUsersValue(t *testing.T) {
	repo, home := fakeMachine(t)
	mkdirHome(t, home, ".codex")
	mine := "model_auto_compact_token_limit = 99000\n"
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	syncOnce(t, repo, home)
	if err := relayCmd(home, nil, "disable"); err != nil {
		t.Fatal(err)
	}
	syncOnce(t, repo, home)
	if got := codexConfig(t, home); got != mine {
		t.Errorf("config.toml = %q, want the user's value untouched", got)
	}
}

func TestSync_CodexEarlyTrigger_HonoursTheHardThresholdEnv(t *testing.T) {
	home := relayHome(t, "", true)
	mkdirHome(t, home, ".codex")
	if err := relayCmd(home, map[string]string{"AVAL_RELAY_HARD_TOKENS": "100000"}, "enable"); err != nil {
		t.Fatal(err)
	}
	if got := codexConfig(t, home); !strings.Contains(got, "= 100000 # aval-relay") {
		t.Errorf("config.toml = %q, want the limit capped by the policy at 100000", got)
	}
}
