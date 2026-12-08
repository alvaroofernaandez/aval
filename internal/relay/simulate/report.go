package simulate

import (
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"text/tabwriter"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// Row is one strategy's cost with its 95% bootstrap interval. The delta is
// the relative change against the first strategy of the report.
type Row struct {
	Name        string  `json:"name"`
	Cost        float64 `json:"cost_usd"`
	CostLo      float64 `json:"cost_lo_usd"`
	CostHi      float64 `json:"cost_hi_usd"`
	DeltaPct    float64 `json:"delta_pct"`
	DeltaLo     float64 `json:"delta_lo_pct"`
	DeltaHi     float64 `json:"delta_hi_pct"`
	Relays      int     `json:"relays"`
	Compactions int     `json:"compactions"`
}

// Report is the result of one evaluation.
type Report struct {
	Sessions  int     `json:"sessions"`
	Requests  int     `json:"requests"`
	Unpriced  int     `json:"unpriced_sessions"`
	Actual    float64 `json:"actual_usd"`
	Resamples int     `json:"resamples"`
	Rows      []Row   `json:"rows"`
}

// Input is what an evaluation replays.
type Input struct {
	Streams   []Stream
	Price     func(model string) (Price, bool)
	Options   Options
	Seed      uint64
	Resamples int // 0 is 1,000
}

// Evaluate replays every priced stream under each strategy and reports the
// costs with a bootstrap 95% interval over sessions. The first strategy is
// the baseline of the deltas.
func Evaluate(in Input, strategies []Strategy) Report {
	rep := Report{Resamples: valueOr(in.Resamples, 1000)}
	costs := make([][]float64, len(strategies)) // [strategy][session]
	rows := make([]Row, len(strategies))
	for i, st := range strategies {
		rows[i].Name = st.Name
	}
	for _, s := range in.Streams {
		p, ok := in.Price(s.Model)
		if !ok || len(s.Reqs) == 0 {
			rep.Unpriced++
			continue
		}
		rep.Sessions++
		rep.Requests += len(s.Reqs)
		rep.Actual += Actual(s, p)
		for i, st := range strategies {
			r := Replay(s, st, in.Options, p)
			costs[i] = append(costs[i], r.Cost)
			rows[i].Cost += r.Cost
			rows[i].Relays += r.Relays
			rows[i].Compactions += r.Compactions
		}
	}
	rep.Rows = bootstrap(rows, costs, rep.Resamples, in.Seed)
	return rep
}

// bootstrap fills the intervals of the rows by resampling sessions with
// replacement; every strategy sees the same resamples, so the deltas are paired.
func bootstrap(rows []Row, costs [][]float64, resamples int, seed uint64) []Row {
	n := 0
	if len(costs) > 0 {
		n = len(costs[0])
	}
	if n == 0 {
		return rows
	}
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	totals := make([][]float64, len(rows))
	deltas := make([][]float64, len(rows))
	sum := make([]float64, len(rows))
	for range resamples {
		clear(sum)
		for range n {
			j := rng.IntN(n)
			for k := range rows {
				sum[k] += costs[k][j]
			}
		}
		for k := range rows {
			totals[k] = append(totals[k], sum[k])
			deltas[k] = append(deltas[k], relative(sum[k], sum[0]))
		}
	}
	for k := range rows {
		rows[k].CostLo, rows[k].CostHi = interval(totals[k])
		rows[k].DeltaPct = relative(rows[k].Cost, rows[0].Cost)
		rows[k].DeltaLo, rows[k].DeltaHi = interval(deltas[k])
	}
	return rows
}

// relative is the change of x against base, as a fraction.
func relative(x, base float64) float64 {
	if base == 0 {
		return 0
	}
	return x/base - 1
}

// interval is the 95% percentile interval of the samples.
func interval(samples []float64) (lo, hi float64) {
	slices.Sort(samples)
	n := float64(len(samples))
	return samples[int(math.Floor(0.025*n))], samples[int(math.Ceil(0.975*n))-1]
}

// SweepResult is a one-parameter search: Report.Rows[0] is the base policy,
// Rows[i+1] the policy with Values[i].
type SweepResult struct {
	Param       string `json:"param"`
	Values      []int  `json:"values"`
	Best        int    `json:"best"`        // index into Values of the lowest cost
	Significant bool   `json:"significant"` // the best beats the base outside its interval
	Report      Report `json:"report"`
}

// ErrUnknownParam is returned by Sweep for a parameter it cannot vary.
var ErrUnknownParam = errors.New("simulate: unknown sweep parameter")

// Sweep varies "hard" (HardTokens) or "coldmin" (ColdMinTokens) of base over
// values and reports each policy against base.
func Sweep(in Input, base relay.Policy, param string, values []int) (SweepResult, error) {
	set := map[string]func(*relay.Policy, int){
		"hard":    func(p *relay.Policy, v int) { p.HardTokens = v },
		"coldmin": func(p *relay.Policy, v int) { p.ColdMinTokens = v },
	}[param]
	if set == nil {
		return SweepResult{}, fmt.Errorf("%w: %q", ErrUnknownParam, param)
	}
	strategies := []Strategy{{Name: "base", Policy: &base}}
	for _, v := range values {
		p := base
		set(&p, v)
		strategies = append(strategies, Strategy{Name: fmt.Sprintf("%s=%dk", param, v/1000), Policy: &p})
	}
	rep := Evaluate(in, strategies)
	res := SweepResult{Param: param, Values: values, Report: rep}
	for i := 1; i < len(rep.Rows); i++ {
		if rep.Rows[i].Cost < rep.Rows[res.Best+1].Cost {
			res.Best = i - 1
		}
	}
	if len(values) > 0 {
		res.Significant = rep.Rows[res.Best+1].DeltaHi < 0
	}
	return res, nil
}

// RenderTable writes the report as a text table.
func RenderTable(w io.Writer, r Report) error {
	fmt.Fprintf(w, "sessions %d, requests %d, actual cost $%.2f, 95%% interval from %d resamples\n", r.Sessions, r.Requests, r.Actual, r.Resamples)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	base := "baseline"
	if len(r.Rows) > 0 {
		base = r.Rows[0].Name
	}
	fmt.Fprintf(tw, "policy\tcost\t95%% interval\tvs %s\t95%% interval\trelays\tcompactions\n", base)
	for _, x := range r.Rows {
		fmt.Fprintf(tw, "%s\t$%.2f\t$%.2f - $%.2f\t%.1f%%\t%.1f%% - %.1f%%\t%d\t%d\n", x.Name, x.Cost, x.CostLo, x.CostHi, 100*x.DeltaPct, 100*x.DeltaLo, 100*x.DeltaHi, x.Relays, x.Compactions)
	}
	return tw.Flush()
}

// RenderSweep writes a sweep as its table and the best value found.
func RenderSweep(w io.Writer, s SweepResult) error {
	fmt.Fprintf(w, "sweep %s\n", s.Param)
	if err := RenderTable(w, s.Report); err != nil || len(s.Values) == 0 {
		return err
	}
	best := s.Report.Rows[s.Best+1]
	verdict := "not distinguishable from the base"
	if s.Significant {
		verdict = "the interval excludes 0"
	}
	_, err := fmt.Fprintf(w, "best %s: %.1f%% (%.1f%% - %.1f%%), %s\n", best.Name, 100*best.DeltaPct, 100*best.DeltaLo, 100*best.DeltaHi, verdict)
	return err
}
