package acp

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

const task = "migrate the parser"

// fillThenWait is the turn of a session that fills its context past the hard
// threshold and then waits for the driver's cancel.
func fillThenWait(a *fakeAgent, session, _ string, cancelled <-chan struct{}) string {
	a.usage(session, 20_000)
	a.usage(session, 250_000)
	select {
	case <-cancelled:
		return "cancelled"
	case <-time.After(10 * time.Second):
		return "end_turn"
	}
}

// relayOnce relays the first session and lets the second one finish.
func relayOnce(a *fakeAgent, session, text string, cancelled <-chan struct{}) string {
	if session == "s1" {
		return fillThenWait(a, session, text, cancelled)
	}
	return "end_turn"
}

func runDriver(t *testing.T, cfg Config, onPrompt func(*fakeAgent, string, string, <-chan struct{}) string) (*fakeAgent, error) {
	t.Helper()
	r, w, a := startAgent(t, onPrompt)
	if cfg.Runtime == "" {
		cfg.Runtime = "fake"
	}
	if cfg.Policy == (relay.Policy{}) {
		cfg.Policy = relay.DefaultPolicy()
	}
	if cfg.Brakes == (relay.Brakes{}) {
		cfg.Brakes = relay.DefaultBrakes()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return a, NewDriver(r, w, cfg).Run(ctx, task)
}

func TestDriver_RelaysAtThresholdWithNewSession(t *testing.T) {
	a, err := runDriver(t, Config{}, relayOnce)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{"initialize", "session/new", "session/prompt s1", "session/cancel s1",
		"session/new", "session/close s1", "session/prompt s2"}
	if got := a.callLog(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
	first := a.prompts["s2"][0]
	if !strings.Contains(first, relay.CapsuleHeader) || !strings.Contains(first, task) {
		t.Fatalf("first prompt of the new session = %q, want the capsule with the task", first)
	}
}

// A7: the new session starts only after the old turn ended.
func TestDriver_NeverOverlapsTheOldTurn(t *testing.T) {
	a, err := runDriver(t, Config{}, relayOnce)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if a.overlap {
		t.Fatal("session/new arrived while the old session was still running a turn")
	}
}

func TestDriver_AgentIgnoringCancelIsStuckAndNoNewSession(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	a, err := runDriver(t, Config{CancelTimeout: 50 * time.Millisecond}, func(a *fakeAgent, s, _ string, _ <-chan struct{}) string {
		a.usage(s, 20_000)
		a.usage(s, 250_000)
		<-release
		return "end_turn"
	})
	if !errors.Is(err, ErrTurnStuck) {
		t.Fatalf("err = %v, want ErrTurnStuck", err)
	}
	if n := strings.Count(strings.Join(a.callLog(), "|"), "session/new"); n != 1 {
		t.Fatalf("session/new calls = %d, want 1 (no relay while the turn runs)", n)
	}
}

// A11: an agent that sends no usage_update is measured from the stream.
func TestDriver_NoUsageUpdate_UsesStreamEstimate(t *testing.T) {
	small := relay.Policy{SoftTokens: 500, HardTokens: 1000, ColdMinTokens: 1000, MinFreedTokens: 100,
		TailTokens: 200, CapsuleTokens: 2000, BoundaryTokens: 1000}
	a, err := runDriver(t, Config{Policy: small}, func(a *fakeAgent, s, _ string, cancelled <-chan struct{}) string {
		if s != "s1" {
			return "end_turn"
		}
		a.text(s, strings.Repeat("x", 4000))
		<-cancelled
		return "cancelled"
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := strings.Join(a.callLog(), "|"); !strings.Contains(got, "session/cancel s1|session/new") {
		t.Fatalf("calls = %s, want a relay from the estimate alone", got)
	}
}

func TestDriver_BelowThresholdNeverRelays(t *testing.T) {
	a, err := runDriver(t, Config{}, func(a *fakeAgent, s, _ string, _ <-chan struct{}) string {
		a.usage(s, 20_000)
		a.usage(s, 60_000)
		return "end_turn"
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if n := len(a.callLog()); n != 3 {
		t.Fatalf("calls = %q, want only initialize, session/new, session/prompt", a.callLog())
	}
}

func TestDriver_BrakeStopsASecondRelay(t *testing.T) {
	a, err := runDriver(t, Config{Brakes: relay.Brakes{MaxChain: 1}}, func(a *fakeAgent, s, text string, c <-chan struct{}) string {
		if s == "s1" {
			return fillThenWait(a, s, text, c)
		}
		a.usage(s, 20_000) // s2 fills too, but the chain is full
		a.usage(s, 250_000)
		return "end_turn"
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if n := strings.Count(strings.Join(a.callLog(), "|"), "session/new"); n != 2 {
		t.Fatalf("session/new calls = %d, want 2 (the first and one relay)", n)
	}
}

// A14: two runtimes in one repo keep chains apart, even with equal session ids.
func TestDriver_ChainsAreKeyedByRuntime(t *testing.T) {
	var mu sync.Mutex
	keys := map[string]int{}
	onLink := func(key string, _ relay.Link) { mu.Lock(); keys[key]++; mu.Unlock() }
	for _, rt := range []string{"gemini", "opencode"} {
		if _, err := runDriver(t, Config{Runtime: rt, OnLink: onLink}, relayOnce); err != nil {
			t.Fatalf("%s: %v", rt, err)
		}
	}
	want := map[string]int{ChainKey("gemini", "s1"): 1, ChainKey("opencode", "s1"): 1}
	if !reflect.DeepEqual(keys, want) || len(want) != 2 {
		t.Fatalf("links by chain = %v, want %v", keys, want)
	}
}

// Jobs are durable: the running ones travel in the capsule, nothing stops them.
func TestDriver_CapsuleCarriesRunningWork(t *testing.T) {
	a, err := runDriver(t, Config{Work: func() []string { return []string{"build job-7"} }}, relayOnce)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if first := a.prompts["s2"][0]; !strings.Contains(first, "build job-7") {
		t.Fatalf("first prompt = %q, want the running work", first)
	}
}

func TestDriver_PermissionIsRejectedUnlessApproved(t *testing.T) {
	ask := func(a *fakeAgent, s, _ string, _ <-chan struct{}) string {
		var out json.RawMessage
		err := a.conn.Call(context.Background(), "session/request_permission", map[string]any{
			"sessionId": s,
			"options":   []map[string]string{{"optionId": "no", "kind": "reject_once"}, {"optionId": "yes", "kind": "allow_once"}},
		}, &out)
		if err != nil {
			t.Errorf("request_permission: %v", err)
		}
		a.perm <- out
		return "end_turn"
	}
	for _, c := range []struct {
		approve bool
		want    string
	}{{false, `{"outcome":{"optionId":"no","outcome":"selected"}}`}, {true, `{"outcome":{"optionId":"yes","outcome":"selected"}}`}} {
		a, err := runDriver(t, Config{Approve: c.approve}, ask)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if got := string(<-a.perm); got != c.want {
			t.Fatalf("approve=%v: outcome = %s, want %s", c.approve, got, c.want)
		}
	}
}

func TestDriver_RefusalIsAnError(t *testing.T) {
	_, err := runDriver(t, Config{}, func(*fakeAgent, string, string, <-chan struct{}) string { return "refusal" })
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("err = %v, want ErrStopped", err)
	}
}

func TestChainKey(t *testing.T) {
	if a, b := ChainKey("gemini", "s1"), ChainKey("opencode", "s1"); a == b || a != "acp-gemini-s1" {
		t.Fatalf("keys = %q and %q", a, b)
	}
	if got := ChainKey("../x", "a/b"); strings.ContainsAny(got, "/\\") {
		t.Fatalf("key %q is not a safe file name", got)
	}
}
