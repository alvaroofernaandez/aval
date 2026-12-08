package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/usage"
	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/simulate"
)

const relaySimulateUsage = "usage: aval relay simulate [--since 14d] [--until 0h] [--project X] [--root <dir>] [--hard N] [--cold-min N] [--compact-at N[,N]] [--floor N] [--sweep hard,coldmin] [--baseline <row>] [--seed N] [--json]  (N is tokens: 200000 or 200k)"

// sweepGrids are the values a sweep tries, in tokens.
var sweepGrids = map[string][]int{
	"hard":    grid(100_000, 400_000, 20_000),
	"coldmin": grid(40_000, 200_000, 20_000),
}

func grid(from, to, step int) []int {
	var g []int
	for v := from; v <= to; v += step {
		g = append(g, v)
	}
	return g
}

// simulateFlags are the parsed flags of `aval relay simulate`.
type simulateFlags struct {
	since, until, project, root, sweep, baseline string
	hard, coldMin, floor                         int
	compactAt                                    []int
	seed                                         uint64
	asJSON                                       bool
}

// tokens parses 200000 or 200k.
func tokens(s string) (int, bool) {
	mult := 1
	if t, ok := strings.CutSuffix(s, "k"); ok {
		s, mult = t, 1000
	}
	n, err := strconv.Atoi(s)
	return n * mult, err == nil && n > 0
}

func parseSimulateFlags(args []string) (simulateFlags, bool) {
	def := relay.DefaultPolicy()
	f := simulateFlags{hard: def.HardTokens, coldMin: def.ColdMinTokens}
	var hard, cold, compact, floor string
	var seed int
	fl := newFlagSet("relay simulate", io.Discard)
	fl.StringVar(&f.since, "since", "14d", "only transcripts written in the last N hours, days or weeks")
	fl.StringVar(&f.until, "until", "0h", "only transcripts written before the last N hours, days or weeks")
	fl.StringVar(&f.project, "project", "", "only projects whose directory name contains this text")
	fl.StringVar(&f.root, "root", "", "read the transcripts under this directory instead of the Claude Code ones")
	fl.StringVar(&hard, "hard", "", "HardTokens of the relay policy")
	fl.StringVar(&cold, "cold-min", "", "ColdMinTokens of the relay policy")
	fl.StringVar(&compact, "compact-at", "217k,267k", "native compaction points to compare")
	fl.StringVar(&floor, "floor", "", "tokens a fresh context holds; default is measured per session")
	fl.StringVar(&f.sweep, "sweep", "", "search hard, coldmin or both (hard,coldmin)")
	fl.StringVar(&f.baseline, "baseline", "", "name of the row the changes are measured against; default is recorded")
	fl.IntVar(&seed, "seed", 1, "seed of the bootstrap")
	fl.BoolVar(&f.asJSON, "json", false, "print the report as JSON")
	if fl.Parse(args) != nil || fl.NArg() > 0 || seed < 0 {
		return f, false
	}
	f.seed = uint64(seed)
	for _, v := range []struct {
		text string
		dst  *int
	}{{hard, &f.hard}, {cold, &f.coldMin}, {floor, &f.floor}} {
		if v.text == "" {
			continue
		}
		n, ok := tokens(v.text)
		if !ok {
			return f, false
		}
		*v.dst = n
	}
	for _, t := range strings.Split(compact, ",") {
		n, ok := tokens(t)
		if !ok {
			return f, false
		}
		f.compactAt = append(f.compactAt, n)
	}
	for _, p := range strings.Split(f.sweep, ",") {
		if _, ok := sweepGrids[p]; !ok && f.sweep != "" {
			return f, false
		}
	}
	return f, true
}

// simulatePrice is the price table of aval's usage report, in USD per million
// tokens; the simulator holds no table of its own.
func simulatePrice(model string) (simulate.Price, bool) {
	p, ok := usage.PriceFor(model)
	return simulate.Price{Input: float64(p.Input) / 100, Output: float64(p.Output) / 100,
		Write5m: float64(p.CacheWrite) / 100, Read: float64(p.CacheRead) / 100}, ok
}

// simulateFiles lists the transcripts under roots written inside [since, until].
func simulateFiles(roots []string, project string, since, until time.Time) []string {
	var files []string
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			if project != "" && !strings.Contains(strings.Split(rel, string(filepath.Separator))[0], project) {
				return nil
			}
			if info, err := d.Info(); err == nil && !info.ModTime().Before(since) && !info.ModTime().After(until) {
				files = append(files, p)
			}
			return nil
		})
	}
	return files
}

// simulateRoots are the transcript directories to read.
func simulateRoots(f simulateFlags, c cmdIO) ([]string, error) {
	if f.root != "" {
		return []string{f.root}, nil
	}
	home, err := userHomeDir(c.env)
	if err != nil {
		return nil, fmt.Errorf("cannot determine home directory: %w", err)
	}
	var roots []string
	for _, r := range usage.Roots(c.env, home) {
		if _, err := os.Stat(r.Dir); err == nil && r.Source == "claude" {
			roots = append(roots, r.Dir)
		}
	}
	return roots, nil
}

// readStreams reads the transcripts read-only; it counts the ones it cannot open.
func readStreams(files []string) (streams []simulate.Stream, unreadable int) {
	for _, p := range files {
		fh, err := os.Open(p)
		if err != nil {
			unreadable++
			continue
		}
		streams = append(streams, simulate.ReadStreams(fh)...)
		_ = fh.Close()
	}
	return streams, unreadable
}

// simulateStrategies are the rows of the main table: the recorded run, native
// compaction at each point, the relay with a warm cache only, and the relay.
func simulateStrategies(f simulateFlags) []simulate.Strategy {
	st := []simulate.Strategy{{Name: "recorded"}}
	for _, n := range f.compactAt {
		st = append(st, simulate.Strategy{Name: fmt.Sprintf("native@%dk", n/1000), CompactAt: n})
	}
	warm, full := relay.DefaultPolicy(), relay.DefaultPolicy()
	warm.HardTokens, warm.ColdMinTokens = f.hard, 1<<30
	full.HardTokens, full.ColdMinTokens = f.hard, f.coldMin
	return append(st,
		simulate.Strategy{Name: fmt.Sprintf("relay hard=%dk warm only", f.hard/1000), Policy: &warm},
		simulate.Strategy{Name: fmt.Sprintf("relay hard=%dk cold-min=%dk", f.hard/1000, f.coldMin/1000), Policy: &full})
}

// withBaseline moves the named strategy first, the baseline of the changes;
// no name keeps the recorded run first.
func withBaseline(st []simulate.Strategy, name string) ([]simulate.Strategy, bool) {
	if name == "" {
		return st, true
	}
	for i, s := range st {
		if s.Name == name {
			return append([]simulate.Strategy{s}, append(st[:i:i], st[i+1:]...)...), true
		}
	}
	return st, false
}

// relaySimulate runs `aval relay simulate`: it replays the local Claude Code
// transcripts against relay policies and prices each one. It only reads the
// transcripts, never touches the network and changes no default.
func relaySimulate(args []string, c cmdIO) error {
	f, ok := parseSimulateFlags(args)
	if !ok {
		return newUsage(relaySimulateUsage)
	}
	now := usageNow()
	since, ok1 := parseSince(f.since, now)
	until, ok2 := parseSince(f.until, now)
	if !ok1 || !ok2 {
		return newUsage(relaySimulateUsage)
	}
	roots, err := simulateRoots(f, c)
	if err != nil {
		return err
	}
	streams, unreadable := readStreams(simulateFiles(roots, f.project, since, until))
	if unreadable > 0 {
		fmt.Fprintf(c.stderr, "skipped %d unreadable transcripts\n", unreadable)
	}
	in := simulate.Input{Streams: streams, Price: simulatePrice, Seed: f.seed, Options: simulate.Options{Floor: f.floor}}
	strategies, ok := withBaseline(simulateStrategies(f), f.baseline)
	if !ok {
		return newUsage(relaySimulateUsage)
	}
	rep := simulate.Evaluate(in, strategies)
	sweeps, err := simulateSweeps(f, in)
	if err != nil {
		return err
	}
	if f.asJSON {
		return json.NewEncoder(c.stdout).Encode(struct {
			Report simulate.Report        `json:"report"`
			Sweeps []simulate.SweepResult `json:"sweeps,omitempty"`
		}{rep, sweeps})
	}
	if err := simulate.RenderTable(c.stdout, rep); err != nil {
		return err
	}
	for _, s := range sweeps {
		fmt.Fprintln(c.stdout)
		if err := simulate.RenderSweep(c.stdout, s); err != nil {
			return err
		}
	}
	return nil
}

// simulateSweeps runs the sweeps the flags ask for around the policy they set.
func simulateSweeps(f simulateFlags, in simulate.Input) ([]simulate.SweepResult, error) {
	base := relay.DefaultPolicy()
	base.HardTokens, base.ColdMinTokens = f.hard, f.coldMin
	var sweeps []simulate.SweepResult
	for _, param := range strings.Split(f.sweep, ",") {
		if param == "" {
			continue
		}
		s, err := simulate.Sweep(in, base, param, sweepGrids[param])
		if err != nil {
			return nil, err
		}
		sweeps = append(sweeps, s)
	}
	return sweeps, nil
}
