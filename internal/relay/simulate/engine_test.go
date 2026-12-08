package simulate

import (
	"math"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// testPrice is $1 per million input, 1.25x a 5 minute write, 2x a 1 hour
// write, 0.1x a read and 5x output.
var testPrice = Price{Input: 1, Output: 5, Write5m: 1.25, Read: 0.1}

var t0 = time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %.9f, want %.9f", name, got, want)
	}
}

// req builds a 1 hour request at minute m.
func req(m int, read, write1h, out int) Request {
	return Request{At: t0.Add(time.Duration(m) * time.Minute), Read: read, Write1h: write1h, Output: out, TTL: TTL1h}
}

var recorded = Strategy{Name: "recorded"}

func TestActualPricesEachClass(t *testing.T) {
	s := Stream{Reqs: []Request{{Input: 1_000_000, Read: 1_000_000, Write5m: 1_000_000, Write1h: 1_000_000, Output: 1_000_000}}}
	near(t, "actual", Actual(s, testPrice), 1+0.1+1.25+2+5)
}

func TestReplayWarmReadsThePrefixAndWritesTheGrowth(t *testing.T) {
	s := Stream{Reqs: []Request{req(0, 0, 100_000, 0), req(1, 100_000, 10_000, 0)}}
	got := Replay(s, recorded, Options{}, testPrice).Cost
	near(t, "cost", got, 100_000*2e-6+100_000*0.1e-6+10_000*2e-6)
}

func TestReplayColdCacheWritesTheWholeContext(t *testing.T) {
	s := Stream{Reqs: []Request{req(0, 0, 100_000, 0), req(90, 100_000, 10_000, 0)}}
	got := Replay(s, recorded, Options{}, testPrice).Cost
	near(t, "cost", got, 100_000*2e-6+110_000*2e-6)
}

// AC-4: the lifetime is read from the session, never assumed.
func TestReplayTTLDecidesColdness(t *testing.T) {
	mk := func(ttl time.Duration) Stream {
		a, b := req(0, 0, 100_000, 0), req(10, 100_000, 10_000, 0)
		a.TTL, b.TTL = ttl, ttl
		if ttl == TTL5m {
			a.Write5m, a.Write1h, b.Write5m, b.Write1h = a.Write1h, 0, b.Write1h, 0
		}
		return Stream{Reqs: []Request{a, b}}
	}
	warm := Replay(mk(TTL1h), recorded, Options{}, testPrice).Cost
	cold := Replay(mk(TTL5m), recorded, Options{}, testPrice).Cost
	near(t, "1h session, 10 min gap", warm, 100_000*2e-6+100_000*0.1e-6+10_000*2e-6)
	near(t, "5m session, 10 min gap", cold, 100_000*1.25e-6+110_000*1.25e-6)
}

func TestReplayUnknownTTLIsNeverCold(t *testing.T) {
	a, b := req(0, 0, 100_000, 0), req(600, 100_000, 10_000, 0)
	a.TTL, b.TTL = 0, 0
	got := Replay(Stream{Reqs: []Request{a, b}}, recorded, Options{}, testPrice).Cost
	near(t, "cost", got, 100_000*1.25e-6+100_000*0.1e-6+10_000*1.25e-6)
}

func TestReplayRelaysThroughDecide(t *testing.T) {
	pol := relay.DefaultPolicy()
	pol.HardTokens = 150_000
	pol.ColdMinTokens = 10_000_000
	s := Stream{Reqs: []Request{req(0, 0, 50_000, 0), req(1, 50_000, 120_000, 0), req(2, 170_000, 1_000, 0)}}
	res := Replay(s, Strategy{Name: "relay", Policy: &pol}, Options{Floor: 50_000}, testPrice)
	if res.Relays != 1 {
		t.Fatalf("relays = %d, want 1 (171k is over HardTokens 150k)", res.Relays)
	}
	pol.HardTokens = 400_000
	if got := Replay(s, Strategy{Name: "relay", Policy: &pol}, Options{Floor: 50_000}, testPrice).Relays; got != 0 {
		t.Errorf("relays = %d, want 0 under a 400k hard threshold", got)
	}
}

// The cost model's stylised case: a cold 150k context on an 85k floor saves
// 130k input-equivalent tokens in one request.
func TestReplayColdRelaySaves130kInputTokens(t *testing.T) {
	pol := relay.DefaultPolicy()
	pol.ColdMinTokens = 100_000
	pol.HardTokens = 10_000_000
	pol.CapsuleTokens, pol.TailTokens = 0, 0
	s := Stream{Reqs: []Request{req(0, 0, 85_000, 0), req(1, 85_000, 65_000, 0), req(120, 150_000, 0, 0)}}
	o := Options{Floor: 85_000}
	kept := Replay(s, recorded, o, testPrice).Cost
	rel := Replay(s, Strategy{Name: "relay", Policy: &pol}, o, testPrice)
	if rel.Relays != 1 {
		t.Fatalf("relays = %d, want 1 on the cold request", rel.Relays)
	}
	near(t, "saved write-equivalent tokens", (kept-rel.Cost)/1e-6, 130_000)
}

func TestReplayNativeCompaction(t *testing.T) {
	s := Stream{Reqs: []Request{req(0, 0, 100_000, 0), req(1, 100_000, 90_000, 0), req(2, 190_000, 31_000, 0)}}
	res := Replay(s, Strategy{Name: "native", CompactAt: 200_000}, Options{Floor: 50_000}, testPrice)
	if res.Compactions != 1 {
		t.Fatalf("compactions = %d, want 1", res.Compactions)
	}
	// request 2 reads nothing from the old cache: the 8k summary call, then
	// the 70k compacted context is written whole.
	want := 100_000*2e-6 + 100_000*0.1e-6 + 90_000*2e-6 + // requests 0 and 1
		(190_000*0.1e-6 + 31_000*2e-6 + 8_000*5e-6) + 70_000*2e-6
	near(t, "cost", res.Cost, want)
}

// A policy that already relayed does not pay the compaction the recording
// went through later.
func TestReplayRecordedShrinkIsNotPaidTwice(t *testing.T) {
	pol := relay.DefaultPolicy()
	pol.HardTokens = 120_000
	pol.ColdMinTokens = 10_000_000
	pol.CapsuleTokens, pol.TailTokens = 0, 0
	s := Stream{Reqs: []Request{req(0, 0, 60_000, 0), req(1, 60_000, 90_000, 0), req(2, 0, 70_000, 0), req(3, 70_000, 1_000, 0)}}
	o := Options{Floor: 60_000}
	rel := Replay(s, Strategy{Name: "relay", Policy: &pol}, o, testPrice)
	rec := Replay(s, recorded, o, testPrice)
	if rel.Relays != 1 || rel.Cost >= rec.Cost {
		t.Errorf("relay cost %.6f relays %d, recorded %.6f: want fewer dollars after one relay", rel.Cost, rel.Relays, rec.Cost)
	}
}
