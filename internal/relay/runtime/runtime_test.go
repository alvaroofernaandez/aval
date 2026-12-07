package runtime

import (
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

var allRuntimes = []string{"pi", "opencode", "kilo", "hermes", "openclaw"}

func shipped(p Profile, s Spike) Profile {
	p.Shim, p.Spike = true, s
	return p
}

func mustLookup(t *testing.T, name string, gen int) Profile {
	t.Helper()
	p, ok := Lookup(name, gen)
	if !ok {
		t.Fatalf("Lookup(%q, %d) found no profile", name, gen)
	}
	return p
}

func tier(p Profile) relay.Tier { return relay.TierOf(p.Caps(), relay.ModeNativeUI) }

func TestProfile_NoShimIsFloor(t *testing.T) {
	for _, n := range allRuntimes {
		p := mustLookup(t, n, 0)
		if p.Caps() != p.Floor {
			t.Errorf("%s: caps %+v, want the floor %+v", n, p.Caps(), p.Floor)
		}
		if tier(p) == relay.T0 {
			t.Errorf("%s: reported T0 with no shim", n)
		}
	}
}

func TestProfile_UnrunSpikeNeverT0(t *testing.T) {
	for _, n := range allRuntimes {
		for _, s := range []Spike{SpikeNotRun, SpikeFailed} {
			if tier(shipped(mustLookup(t, n, 0), s)) == relay.T0 {
				t.Errorf("%s with spike %d: T0", n, s)
			}
		}
	}
}

func TestProfile_PassedSpikeIsT0(t *testing.T) {
	if got := tier(shipped(mustLookup(t, "pi", 0), SpikePassed)); got != relay.T0 {
		t.Errorf("tier = %v, want T0", got)
	}
}

func TestProfile_OpenCodeV1_FallsToT1(t *testing.T) {
	if got := tier(shipped(mustLookup(t, "opencode", 1), SpikePassed)); got != relay.T1 {
		t.Errorf("v1 tier = %v, want T1", got)
	}
	if got := tier(shipped(mustLookup(t, "kilo", 0), SpikePassed)); got != relay.T1 {
		t.Errorf("kilo tier = %v, want T1 until it is on a v2 base", got)
	}
}

func TestLookup_Aliases(t *testing.T) {
	aliases := map[string]string{
		"Pi": "pi", "pi-coding-agent": "pi", "OpenCode": "opencode", "kilo-code": "kilo",
		"hermes-agent": "hermes", "OpenClaw": "openclaw",
	}
	for alias, want := range aliases {
		if p := mustLookup(t, alias, 0); p.Name != want {
			t.Errorf("Lookup(%q) = %q, want %q", alias, p.Name, want)
		}
	}
	if _, ok := Lookup("mystery-agent", 0); ok {
		t.Error("an unknown client got a profile")
	}
}

func TestConflict_OtherOccupantNeedsConfig(t *testing.T) {
	h := mustLookup(t, "hermes", 0)
	if f, ok := Conflict(h, "lcm", false); !ok || f.Code != FindSlotConflict || f.Detail != "lcm" {
		t.Errorf("Conflict = %+v, %v; want a slot-conflict naming lcm", f, ok)
	}
	if _, ok := Conflict(h, "lcm", true); ok {
		t.Error("a configured takeover is not a conflict")
	}
	if _, ok := Conflict(h, "", false); ok {
		t.Error("an empty slot is not a conflict")
	}
	if _, ok := Conflict(h, "aval", false); ok {
		t.Error("our own occupant is not a conflict")
	}
	if _, ok := Conflict(mustLookup(t, "pi", 0), "x", false); ok {
		t.Error("pi has no single-occupant slot")
	}
}
