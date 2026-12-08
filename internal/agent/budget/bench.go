package budget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Target is one thing `aval bench` measures: an aval invocation, the stdin it
// is given and the p95 ceiling it must stay under.
type Target struct {
	Group  string
	Name   string
	Args   []string
	Stdin  []byte
	Budget time.Duration
	Exe    string // runs this program instead of aval (zsh)
	Skip   string // why the target is not measured here; empty when it is
}

// Measure runs a target once and returns how long it took.
type Measure func(Target) (time.Duration, error)

// BenchOptions configures Bench.
type BenchOptions struct {
	Runs    int
	Only    string
	Targets []Target
	Measure Measure
}

// BenchRow is the aggregate of one target; raw samples are never kept.
type BenchRow struct {
	Group    string  `json:"group"`
	Name     string  `json:"name"`
	Runs     int     `json:"runs"`
	P50Ms    float64 `json:"p50_ms"`
	P95Ms    float64 `json:"p95_ms"`
	MaxMs    float64 `json:"max_ms"`
	BudgetMs float64 `json:"budget_ms"`
	Over     bool    `json:"over"`
	Skipped  bool    `json:"skipped,omitempty"`
}

// BenchReport is the result of Bench.
type BenchReport struct {
	Rows []BenchRow `json:"rows"`
	Over bool       `json:"over_budget"`
}

// ErrUnknownGroup is returned when Only names no group of the registry.
var ErrUnknownGroup = errors.New("unknown bench group")

// Bench measures every selected target: one discarded warm-up, then Runs
// samples aggregated into p50, p95 and max.
func Bench(opt BenchOptions) (*BenchReport, error) {
	if opt.Runs <= 0 {
		opt.Runs = 20
	}
	targets := opt.Targets
	if opt.Only != "" {
		targets = nil
		for _, t := range opt.Targets {
			if t.Group == opt.Only {
				targets = append(targets, t)
			}
		}
		if len(targets) == 0 {
			return nil, fmt.Errorf("%w %q", ErrUnknownGroup, opt.Only)
		}
	}
	rep := &BenchReport{}
	for _, t := range targets {
		if t.Skip != "" {
			rep.Rows = append(rep.Rows, BenchRow{Group: t.Group, Name: t.Name, BudgetMs: ms(t.Budget), Skipped: true})
			continue
		}
		if _, err := opt.Measure(t); err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
		samples := make([]float64, 0, opt.Runs)
		for i := 0; i < opt.Runs; i++ {
			d, err := opt.Measure(t)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", t.Name, err)
			}
			samples = append(samples, float64(d)/float64(time.Millisecond))
		}
		sort.Float64s(samples)
		row := BenchRow{
			Group: t.Group, Name: t.Name, Runs: opt.Runs,
			P50Ms:    round(percentile(samples, 0.50)),
			P95Ms:    round(percentile(samples, 0.95)),
			MaxMs:    round(samples[len(samples)-1]),
			BudgetMs: ms(t.Budget),
		}
		row.Over = row.P95Ms > row.BudgetMs
		rep.Over = rep.Over || row.Over
		rep.Rows = append(rep.Rows, row)
	}
	return rep, nil
}

// benchHooks are the hooks `aval sync` installs that run on a hot path, with
// the event and matcher they are installed for (config/claude/settings.json).
var benchHooks = []hookSpec{
	{event: "PreToolUse", matcher: "Bash", command: "hook guard"},
	{event: "PreToolUse", matcher: "Bash", command: "hook rate-guard"},
	{event: "PreToolUse", matcher: "Bash", command: "hook secrets-wrap"},
	{event: "PreToolUse", matcher: "Edit", command: "hook plan-gate"},
	{event: "PreToolUse", matcher: "Edit", command: "hook lessons"},
	{event: "PostToolUse", matcher: "Edit", command: "hook fmt"},
	{event: "Stop", command: "hook done-gate"},
}

const statuslinePayload = `{"model":{"display_name":"aval-bench"},"workspace":{"current_dir":"."}}`

// BenchTargets is the registry: the hooks (budgets from budgetFor, the same
// ones `aval budget` enforces) and the status line. home is the throwaway HOME
// the payloads point at.
func BenchTargets(home string, hookBudget time.Duration) []Target {
	var out []Target
	for _, h := range benchHooks {
		args := strings.Fields(h.command)
		out = append(out, Target{
			Group: "hooks", Name: strings.Join(args, " "),
			Args: args, Stdin: payload(h, home),
			Budget: budgetFor(h.command, nil, hookBudget),
		})
	}
	declared, _ := json.Marshal(map[string]any{
		"session_id": "aval-budget", "hook_event_name": "PreToolUse", "tool_name": "Bash",
		"cwd": benchRepo(home), "tool_input": map[string]string{"command": benchDeclared},
	})
	root := filepath.Dir(benchRepo(home))
	return append(out, Target{
		Group: "hooks", Name: "hook secrets-wrap (declared)",
		Args: []string{"hook", "secrets-wrap"}, Stdin: declared,
		Budget: min(guardBudget, hookBudget), // ADR 0013: the guard's budget
	}, Target{
		Group: "statusline", Name: "statusline", Args: []string{"statusline"},
		Stdin: []byte(statuslinePayload), Budget: hookBudget,
	}, Target{
		Group: "doctor", Name: "doctor", Args: []string{"--repo", root, "doctor"}, Budget: cliBudget,
	}, Target{
		Group: "sync", Name: "sync --dry-run", Args: []string{"--repo", root, "sync", "--dry-run"}, Budget: cliBudget,
	}, zshTarget())
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

// zshTarget is the interactive shell startup. zsh runs on macOS and Linux
// only; anywhere else, or without zsh on PATH, the target is reported skipped.
func zshTarget() Target {
	t := Target{Group: "zsh", Name: "zsh startup", Args: []string{"-i", "-c", "exit"}, Budget: zshBudget}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip = "zsh startup is measured on macOS and Linux only"
		return t
	}
	exe, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip = "zsh not found on PATH"
		return t
	}
	t.Exe = exe
	return t
}

// cliBudget is the offline ceiling of a CLI command (v0.3.0); zshBudget is the
// interactive startup budget of tests/shell_startup_test.go.
const (
	cliBudget = time.Second
	zshBudget = 80 * time.Millisecond
)

// benchDeclared is the command the bench repository's manifest declares.
const benchDeclared = "npm run deploy"

func benchRepo(home string) string { return filepath.Join(home, "bench-repo", "web") }

// SeedBenchRepo writes the repository the bench targets run in: a .git folder,
// an empty install.manifest (doctor and sync) and, one level up, a secrets
// manifest that declares benchDeclared.
func SeedBenchRepo(home string) error {
	root := filepath.Dir(benchRepo(home))
	for _, d := range []string{filepath.Join(root, ".git"), filepath.Join(root, ".aval"), benchRepo(home)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(root, "install.manifest"), []byte("# bench\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, ".aval", "secrets.manifest"), []byte("run "+benchDeclared+"\n"), 0o644)
}

// RenderBenchJSON prints the report as indented JSON: aggregates, no samples.
func RenderBenchJSON(w io.Writer, r *BenchReport) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// isolatedEnv is base with every variable that locates user state replaced by
// the throwaway home, so a bench never reads or writes the real configuration.
func isolatedEnv(base []string, home string) []string {
	drop := []string{"HOME=", "USERPROFILE=", "XDG_CONFIG_HOME=", "XDG_STATE_HOME=", "XDG_CACHE_HOME=", "XDG_DATA_HOME="}
	out := make([]string, 0, len(base)+2)
outer:
	for _, kv := range base {
		for _, d := range drop {
			if strings.HasPrefix(kv, d) {
				continue outer
			}
		}
		out = append(out, kv)
	}
	return append(out, "HOME="+home, "USERPROFILE="+home)
}

// ExecMeasure runs target t as the executable exe, the way a user's agent
// would, in the throwaway home. The clock is monotonic.
func ExecMeasure(exe, home string, timeout time.Duration) Measure {
	return func(t Target) (time.Duration, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if t.Exe != "" {
			exe = t.Exe
		}
		cmd := exec.CommandContext(ctx, exe, t.Args...)
		cmd.Stdin = bytes.NewReader(t.Stdin)
		cmd.Dir = home
		cmd.Env = isolatedEnv(os.Environ(), home)
		cmd.WaitDelay = 50 * time.Millisecond
		start := time.Now()
		_ = cmd.Run() // a hook's exit status is not its latency
		d := time.Since(start)
		if ctx.Err() != nil {
			return 0, fmt.Errorf("timed out after %s", timeout)
		}
		return d, nil
	}
}
