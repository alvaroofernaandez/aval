package hookdialect

import (
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// A spike that did not pass downgrades the tier to the floor; passing it
// restores the documented one.
func TestDialect_TierFollowsTheSpike(t *testing.T) {
	d := All["codex"]
	if got := d.Tier(); got != relay.T3 {
		t.Errorf("unverified: got %v, want T3", got)
	}
	d.Verified = true
	if got := d.Tier(); got != relay.T1 {
		t.Errorf("verified: got %v, want T1", got)
	}
}

func TestDecode_ReadsTheRuntimeKeys(t *testing.T) {
	d := Dialect{Keys: Keys{Session: []string{"conversationId", "session_id"}, CWD: []string{"cwd"}}}
	in, err := Decode(d, []byte(`{"session_id":"a","conversationId":"b","cwd":"/w"}`))
	if err != nil || in.Session != "b" || in.CWD != "/w" {
		t.Fatalf("got %+v, %v; want the first key present", in, err)
	}
	if _, err := Decode(d, []byte(`[1]`)); err == nil {
		t.Fatal("a payload that is not an object must be an error")
	}
}

func TestDecode_TakesTheFirstOfAListOfRoots(t *testing.T) {
	d := Dialect{Keys: Keys{CWD: []string{"cwd", "workspace_roots"}}}
	in, err := Decode(d, []byte(`{"workspace_roots":["/a","/b"]}`))
	if err != nil || in.CWD != "/a" {
		t.Fatalf("got %+v, %v; want /a", in, err)
	}
}

// No spike has run, so no runtime may claim more than the floor.
func TestAll_UnverifiedRuntimesStayAtTheFloor(t *testing.T) {
	for name, d := range All {
		if d.Verified || d.Tier() != relay.T3 {
			t.Errorf("%s: verified=%v tier=%v, want unverified at T3", name, d.Verified, d.Tier())
		}
	}
	if len(All) != 10 {
		t.Errorf("%d dialects, want the ten of #69", len(All))
	}
}
