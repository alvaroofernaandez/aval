package simulate

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

func priced(string) (Price, bool) { return testPrice, true }

// growStream is a 1 hour stream that starts at floor tokens and grows by step
// per request, one request a minute.
func growStream(floor, step, n int) Stream {
	s := Stream{Model: "m"}
	for i := range n {
		r := Request{At: t0.Add(time.Duration(i) * time.Minute), TTL: TTL1h, Output: 500}
		if i == 0 {
			r.Write1h = floor
		} else {
			r.Read, r.Write1h = floor+(i-1)*step, step
		}
		s.Reqs = append(s.Reqs, r)
	}
	return s
}

func hardPolicy(hard int) *relay.Policy {
	p := relay.DefaultPolicy()
	p.HardTokens, p.ColdMinTokens = hard, 1<<30
	return &p
}

// A mix of short sessions that peak at 140k and long ones that reach 600k.
func mixedStreams() []Stream {
	var out []Stream
	for i := range 8 {
		out = append(out, growStream(50_000, 3_000, 25+i), growStream(50_000, 5_000, 100+i))
	}
	return out
}

func TestEvaluateIntervalsBracketTheCost(t *testing.T) {
	in := Input{Streams: mixedStreams(), Price: priced, Seed: 7}
	rep := Evaluate(in, []Strategy{recorded, {Name: "relay", Policy: hardPolicy(200_000)}})
	if rep.Sessions != 16 || rep.Resamples != 1000 || len(rep.Rows) != 2 {
		t.Fatalf("report = %+v", rep)
	}
	base, rel := rep.Rows[0], rep.Rows[1]
	if base.DeltaPct != 0 || base.DeltaLo != 0 || base.DeltaHi != 0 {
		t.Errorf("baseline delta = %v [%v, %v], want 0", base.DeltaPct, base.DeltaLo, base.DeltaHi)
	}
	if !(rel.CostLo <= rel.Cost && rel.Cost <= rel.CostHi) {
		t.Errorf("cost %v outside its interval [%v, %v]", rel.Cost, rel.CostLo, rel.CostHi)
	}
	if rel.Relays == 0 || !(rel.DeltaPct < 0 && rel.DeltaHi < 0) {
		t.Errorf("relay delta = %v [%v, %v] relays %d, want a saving whose interval excludes 0", rel.DeltaPct, rel.DeltaLo, rel.DeltaHi, rel.Relays)
	}
	if rep.Actual <= 0 {
		t.Errorf("actual = %v, want the recorded cost", rep.Actual)
	}
}

func TestEvaluateIsDeterministicAndSkipsUnpricedModels(t *testing.T) {
	streams := append(mixedStreams(), Stream{Model: "unknown", Reqs: growStream(1, 1, 3).Reqs})
	price := func(m string) (Price, bool) { return testPrice, m != "unknown" }
	in := Input{Streams: streams, Price: price, Seed: 3}
	a := Evaluate(in, []Strategy{recorded, {Name: "r", Policy: hardPolicy(200_000)}})
	b := Evaluate(in, []Strategy{recorded, {Name: "r", Policy: hardPolicy(200_000)}})
	if a.Unpriced != 1 || a.Sessions != 16 {
		t.Errorf("unpriced %d sessions %d, want 1 and 16", a.Unpriced, a.Sessions)
	}
	if a.Rows[1] != b.Rows[1] {
		t.Errorf("same seed gave %+v and %+v", a.Rows[1], b.Rows[1])
	}
}

// AC-3: the optimum is interior: a lower HardTokens rewrites the floor too
// often, a higher one rereads a larger context. The oracle replays the
// sessions directly, without the sweep or the bootstrap.
func TestSweepHardFindsTheOptimum(t *testing.T) {
	in := Input{Streams: mixedStreams(), Price: priced, Seed: 1}
	values := []int{100_000, 150_000, 200_000, 300_000, 450_000}
	res, err := Sweep(in, *hardPolicy(300_000), "hard", values)
	if err != nil {
		t.Fatal(err)
	}
	best := math.Inf(1)
	want := -1
	for i, v := range values { // the oracle replays the sessions directly
		var c float64
		for _, s := range in.Streams {
			c += Replay(s, Strategy{Policy: hardPolicy(v)}, Options{}, testPrice).Cost
		}
		if c < best {
			best, want = c, i
		}
	}
	if res.Best != want || values[res.Best] != 200_000 {
		t.Errorf("best = %d (%d tokens), oracle %d, want 200k", res.Best, values[res.Best], want)
	}
	row := res.Report.Rows[res.Best+1]
	if !res.Significant || row.DeltaHi >= 0 {
		t.Errorf("significant = %v, delta [%v, %v], want a saving over 300k with an interval below 0", res.Significant, row.DeltaLo, row.DeltaHi)
	}
}

func TestSweepColdMinFindsTheOptimum(t *testing.T) {
	var streams []Stream
	for range 6 { // a 120k context, then a two hour pause, then more work
		s := growStream(50_000, 10_000, 8)
		s.Reqs = append(s.Reqs, Request{At: t0.Add(3 * time.Hour), Read: 120_000, Write1h: 5_000, Output: 500, TTL: TTL1h})
		streams = append(streams, s)
	}
	base := relay.DefaultPolicy()
	base.HardTokens = 1 << 30
	res, err := Sweep(Input{Streams: streams, Price: priced, Seed: 1}, base, "coldmin", []int{50_000, 100_000, 150_000})
	if err != nil {
		t.Fatal(err)
	}
	if got := []int{50_000, 100_000, 150_000}[res.Best]; got > 100_000 {
		t.Errorf("best coldmin = %d, want one that relays the cold 125k context", got)
	}
	if rows := res.Report.Rows; rows[3].Cost <= rows[res.Best+1].Cost {
		t.Errorf("150k cost %v, best %v: 150k never relays so must cost more", rows[3].Cost, rows[res.Best+1].Cost)
	}
}

func TestSweepRejectsAnUnknownParameter(t *testing.T) {
	_, err := Sweep(Input{}, relay.DefaultPolicy(), "soft", []int{1})
	if !errors.Is(err, ErrUnknownParam) {
		t.Errorf("err = %v, want ErrUnknownParam", err)
	}
}

func TestRenderTable(t *testing.T) {
	rep := Report{Sessions: 2, Requests: 10, Actual: 12.5, Resamples: 1000, Rows: []Row{
		{Name: "recorded", Cost: 10, CostLo: 8, CostHi: 12},
		{Name: "relay", Cost: 9.5, CostLo: 7.5, CostHi: 11, DeltaPct: -0.05, DeltaLo: -0.09, DeltaHi: -0.01, Relays: 3, Compactions: 1},
	}}
	var b bytes.Buffer
	if err := RenderTable(&b, rep); err != nil {
		t.Fatal(err)
	}
	want := `sessions 2, requests 10, actual cost $12.50, 95% interval from 1000 resamples
policy    cost    95% interval    vs recorded  95% interval   relays  compactions
recorded  $10.00  $8.00 - $12.00  0.0%         0.0% - 0.0%    0       0
relay     $9.50   $7.50 - $11.00  -5.0%        -9.0% - -1.0%  3       1
`
	if b.String() != want {
		t.Errorf("table:\n%s\nwant:\n%s", b.String(), want)
	}
}

func TestReportJSONRoundTrips(t *testing.T) {
	rep := Evaluate(Input{Streams: mixedStreams(), Price: priced, Seed: 2}, []Strategy{recorded, {Name: "r", Policy: hardPolicy(200_000)}})
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Rows) != 2 || back.Rows[1] != rep.Rows[1] {
		t.Errorf("round trip lost data: %+v", back)
	}
}

func TestRenderSweepNamesTheBestAndItsSignificance(t *testing.T) {
	rep := Report{Resamples: 1000, Rows: []Row{
		{Name: "base", Cost: 10},
		{Name: "hard=200k", Cost: 9, DeltaPct: -0.1, DeltaLo: -0.2, DeltaHi: -0.05},
		{Name: "hard=300k", Cost: 10},
	}}
	var sig, flat bytes.Buffer
	if err := RenderSweep(&sig, SweepResult{Param: "hard", Values: []int{200_000, 300_000}, Best: 0, Significant: true, Report: rep}); err != nil {
		t.Fatal(err)
	}
	if err := RenderSweep(&flat, SweepResult{Param: "hard", Values: []int{200_000, 300_000}, Best: 0, Report: rep}); err != nil {
		t.Fatal(err)
	}
	wantSig := "best hard=200k: -10.0% (-20.0% - -5.0%), the interval excludes 0\n"
	wantFlat := "best hard=200k: -10.0% (-20.0% - -5.0%), not distinguishable from the base\n"
	if !strings.Contains(sig.String(), wantSig) || !strings.Contains(flat.String(), wantFlat) || !strings.HasPrefix(sig.String(), "sweep hard\n") {
		t.Errorf("sweep output:\n%s\n%s", sig.String(), flat.String())
	}
}
