package tests

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// spawnShims are the programs a hook could start. Each is replaced by a shim
// that logs its name, so a hook that spawns one on its no-op path is caught.
var spawnShims = []string{
	"git", "rtk", "gofmt", "goimports", "prettier", "biome", "ruff", "rustfmt",
	"sh", "bash", "zsh", "node", "npx", "go", "python3", "security", "secret-tool",
	"tmux", "herdr", "engram", "curl", "aval",
}

// TestHookSpawnNoProcessOnTheNoOpPath runs every agent hook on an empty
// payload outside any repository: there is nothing to do, so ADR 0007 says no
// process may start.
func TestHookSpawnNoProcessOnTheNoOpPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shims are shell scripts")
	}
	bin := avalBin(t)
	shims, logf := t.TempDir(), filepath.Join(t.TempDir(), "spawned")
	for _, name := range spawnShims {
		write(t, filepath.Join(shims, name), "#!/bin/sh\necho "+name+" >> "+logf+"\n")
		if err := os.Chmod(filepath.Join(shims, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, hook := range []string{
		"lessons", "repo-profile", "plan-gate", "rate-guard", "guard", "rtk-rewrite", "secrets-wrap", "fmt", "done-gate",
		"relay-precompact", "relay-sessionstart", "relay-prompt", "relay-sessionend",
		"relay codex SessionStart", "relay qwen PreCompact",
	} {
		t.Run(strings.ReplaceAll(hook, " ", "_"), func(t *testing.T) {
			dir, home := t.TempDir(), t.TempDir()
			os.Remove(logf)
			r := run(dir, isoEnv(home, "PATH="+shims), "{}", bin, append([]string{"hook"}, strings.Fields(hook)...)...)
			if r.Code != 0 {
				t.Fatalf("exit %d: %s", r.Code, r.Out())
			}
			if b, err := os.ReadFile(logf); err == nil {
				t.Errorf("spawned on the no-op path: %s", strings.Join(strings.Fields(string(b)), ", "))
			}
		})
	}
}
