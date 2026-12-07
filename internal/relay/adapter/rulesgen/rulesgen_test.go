package rulesgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

const repoTemplate = "../../../../config/shared/relay-rules.tmpl"

func realTemplate(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(repoTemplate)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func lines(s string) int { return len(strings.Split(strings.TrimSpace(s), "\n")) }

func TestRules_BlockSizeByTier(t *testing.T) {
	tmpl := realTemplate(t)
	got := map[relay.Tier]string{}
	for _, tier := range []relay.Tier{relay.T0, relay.T1, relay.T2, relay.T3, relay.T4} {
		b, err := Block(tmpl, tier)
		if err != nil {
			t.Fatalf("%v: %v", tier, err)
		}
		got[tier] = b
	}
	if got[relay.T0] != "" {
		t.Errorf("T0 block = %q, want none", got[relay.T0])
	}
	for _, tier := range []relay.Tier{relay.T1, relay.T2} {
		if n := lines(got[tier]); got[tier] == "" || n > 2 {
			t.Errorf("%v block is %d lines, want 1 or 2:\n%s", tier, n, got[tier])
		}
	}
	t3 := got[relay.T3]
	for _, w := range []string{"relay: due", "relay_checkpoint", "relay_resume", "job_run"} {
		if !strings.Contains(t3, w) {
			t.Errorf("T3 block lacks %q:\n%s", w, t3)
		}
	}
	if words := len(strings.Fields(t3)); words > 150 {
		t.Errorf("T3 block is %d words, want about 120 (at most 150)", words)
	}
	// A13: the MCP server is blocked, so the person pastes the capsule.
	t4 := got[relay.T4]
	if !strings.Contains(t4, "aval relay resume --print") || strings.Contains(t4, "relay_status") || lines(t4) > 3 {
		t.Errorf("T4 block must point at resume --print and need no MCP, in at most 3 lines:\n%s", t4)
	}
}

func fixtureRepo(t *testing.T) (repo, agents string) {
	t.Helper()
	repo = t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "config", "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config", "shared", "relay-rules.tmpl"), []byte(realTemplate(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	rt := Runtimes[0]
	agents = filepath.Join(repo, filepath.FromSlash(rt.Path))
	if err := os.MkdirAll(filepath.Dir(agents), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agents, []byte("# rules\n\nmine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo, agents
}

func TestRulesSync_CheckDetectsDrift(t *testing.T) {
	repo, agents := fixtureRepo(t)

	drift, err := Sync(repo, true)
	if err != nil || len(drift) != 1 {
		t.Fatalf("check on a file without the block = %v, %v; want one drifted path", drift, err)
	}
	if raw, _ := os.ReadFile(agents); string(raw) != "# rules\n\nmine\n" {
		t.Fatalf("check wrote the file: %q", raw)
	}

	if _, err := Sync(repo, false); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(agents)
	if !strings.HasPrefix(string(raw), "# rules\n\nmine\n") || !strings.Contains(string(raw), "<!-- aval:relay:begin -->") {
		t.Fatalf("sync lost the person's text or wrote no block:\n%s", raw)
	}
	if drift, err := Sync(repo, true); err != nil || len(drift) != 0 {
		t.Fatalf("check after sync = %v, %v; want in sync", drift, err)
	}

	edited := strings.Replace(string(raw), "relay_resume", "relay_resumed", 1)
	if err := os.WriteFile(agents, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if drift, _ := Sync(repo, true); len(drift) != 1 {
		t.Fatalf("a hand-edited block was not reported: %v", drift)
	}
	if _, err := Sync(repo, false); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(agents); string(again) != string(raw) {
		t.Fatalf("sync is not idempotent or did not restore the block")
	}
}
