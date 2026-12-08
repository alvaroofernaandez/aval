package simulate

import (
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// Strategy is a way to keep a context small. Policy relays when
// Policy.Decide says so; CompactAt compacts natively at that many tokens.
// Neither set is the recorded run.
type Strategy struct {
	Name      string
	Policy    *relay.Policy
	CompactAt int
}

// Options tune the replay; zero values take the defaults noted.
type Options struct {
	Floor              int  // tokens a fresh context holds; 0 measures the first request
	Window             int  // model window for the policy caps; 0 unknown
	SummaryTokens      int  // output of a native compaction; 0 is 8k
	CompactedExtra     int  // tokens kept after a native compaction on top of the floor; 0 is 20k
	ReplaceKeepsPrefix bool // a relay keeps the floor cached while the cache is warm
}

// Result is the modelled cost of a stream under a strategy.
type Result struct {
	Cost        float64 // USD
	Relays      int
	Compactions int
}

// usd is the price of tokens at perM USD per million.
func usd(tokens int, perM float64) float64 { return float64(tokens) * perM / 1e6 }

// write is the price per million of a cache write that lives ttl: 2x input
// for one hour, the 5 minute rate otherwise (also when the lifetime is unknown).
func (p Price) write(ttl time.Duration) float64 {
	if ttl == TTL1h {
		return 2 * p.Input
	}
	return p.Write5m
}

// Actual is the cost the transcript recorded, from its own usage fields.
func Actual(s Stream, p Price) float64 {
	var c float64
	for _, r := range s.Reqs {
		c += usd(r.Input, p.Input) + usd(r.Read, p.Read) + usd(r.Write5m, p.Write5m) +
			usd(r.Write1h, 2*p.Input) + usd(r.Output, p.Output)
	}
	return c
}

// replayer is the state of one Replay: the virtual context and the previous
// request, which the cache model reads.
type replayer struct {
	st                    Strategy
	o                     Options
	p                     Price
	floor, summary, extra int
	prev, prevRec         int // virtual and recorded context of the previous request
	prevAt                time.Time
	prevTTL               time.Duration
	res                   Result
}

// Replay costs the stream under the strategy with the cache model: a warm
// request reads the previous context and writes its growth; a request after
// the cache expired, the first one, or one that follows a shrink writes it
// whole. The context follows the recorded growth. A recorded shrink (a native
// compaction) shrinks it only when it is the larger, so a strategy that
// already freed the context does not pay it again.
func Replay(s Stream, st Strategy, o Options, p Price) Result {
	if len(s.Reqs) == 0 {
		return Result{}
	}
	rp := replayer{st: st, o: o, p: p, floor: o.Floor,
		summary: valueOr(o.SummaryTokens, 8_000), extra: valueOr(o.CompactedExtra, 20_000)}
	if rp.floor == 0 {
		rp.floor = s.Reqs[0].Context()
	}
	for i, r := range s.Reqs {
		rp.step(i, r)
	}
	return rp.res
}

// grow is the virtual context of request i and whether it must be written whole.
func (rp *replayer) grow(i int, rec int) (v int, rewrite bool) {
	switch {
	case i == 0:
		return rec, true
	case rec >= rp.prevRec:
		return rp.prev + rec - rp.prevRec, false
	}
	v = min(rp.prev, rec)
	return v, v < rp.prev
}

func (rp *replayer) step(i int, r Request) {
	rec := r.Context()
	v, rewrite := rp.grow(i, rec)
	var age time.Duration
	if i > 0 && !r.At.IsZero() && !rp.prevAt.IsZero() {
		age = r.At.Sub(rp.prevAt)
	}
	warm := i > 0 && !(rp.prevTTL > 0 && age > rp.prevTTL)
	cached := 0
	if warm && !rewrite {
		cached = min(rp.prev, v)
	}
	if i > 0 {
		v, cached = rp.act(v, cached, warm, age, r)
	}
	rp.res.Cost += usd(cached, rp.p.Read) + usd(v-cached, rp.p.write(r.TTL)) + usd(r.Output, rp.p.Output)
	rp.prev, rp.prevRec, rp.prevAt, rp.prevTTL = v, rec, r.At, r.TTL
}

// act applies the strategy to the context v of a request and returns the
// context it sends and how much of it is read from the cache.
func (rp *replayer) act(v, cached int, warm bool, age time.Duration, r Request) (int, int) {
	p := rp.p
	switch {
	case rp.st.CompactAt > 0 && v >= rp.st.CompactAt:
		rp.res.Cost += usd(cached, p.Read) + usd(v-cached, p.write(r.TTL)) + usd(rp.summary, p.Output)
		rp.res.Compactions++
		return min(v, rp.floor+rp.extra), 0
	case rp.st.Policy != nil:
		snap := relay.Snapshot{Reading: relay.Reading{Tokens: v, Window: rp.o.Window, FloorTokens: rp.floor}, CacheAge: age, CacheTTL: rp.prevTTL}
		if rp.st.Policy.Decide(snap).Action != relay.ActionRelay {
			return v, cached
		}
		kept := min(v, rp.floor+rp.st.Policy.CapsuleTokens+rp.st.Policy.TailTokens)
		if kept >= v {
			return v, cached
		}
		rp.res.Relays++
		if rp.o.ReplaceKeepsPrefix && warm {
			return kept, min(rp.floor, kept)
		}
		return kept, 0
	}
	return v, cached
}

func valueOr(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}
