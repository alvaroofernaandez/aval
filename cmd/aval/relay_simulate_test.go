package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// simLine is a synthetic, content-free assistant entry of a 1 hour session.
func simLine(at time.Time, id string, read, write, out int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"r%s","message":{"id":"m%s","model":"claude-opus-5-5","usage":{"input_tokens":0,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d,"output_tokens":%d,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":%d}}}}`,
		at.Format(time.RFC3339), id, id, read, write, out, write)
}

// simRoot writes sessions that grow 5k a request from a 50k floor.
func simRoot(t *testing.T, sessions, requests int) string {
	t.Helper()
	root := t.TempDir()
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for s := range sessions {
		var lines []string
		for i := range requests + s {
			at := start.Add(time.Duration(i) * time.Minute)
			if i == 0 {
				lines = append(lines, simLine(at, fmt.Sprint(s, "-", i), 0, 50_000, 300))
				continue
			}
			lines = append(lines, simLine(at, fmt.Sprint(s, "-", i), 50_000+(i-1)*5_000, 5_000, 300))
		}
		dir := filepath.Join(root, "proj-"+strconv.Itoa(s%2))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("s%d.jsonl", s)), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func simRun(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(append([]string{"relay", "simulate"}, args...), strings.NewReader(""), &out, &errb, func(string) string { return "" })
	return out.String(), errb.String(), code
}

// simTreeHash is the hash of every file name and content under dir.
func simTreeHash(t *testing.T, dir string) [32]byte {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		h.Write([]byte(p))
		h.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

// AC-1: the replay is read-only over the transcripts.
func TestRelaySimulateLeavesTheTranscriptsUntouched(t *testing.T) {
	root := simRoot(t, 6, 90)
	before := simTreeHash(t, root)
	if _, errs, code := simRun(t, "--root", root); code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if simTreeHash(t, root) != before {
		t.Error("the transcripts changed during the replay")
	}
}

// AC-1: hooks and the statusline never load the simulator: only its own
// command file imports the package.
func TestOnlyTheSimulateCommandImportsTheSimulator(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "relay_simulate.go" {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			if strings.HasSuffix(imp.Path.Value, `relay/simulate"`) {
				t.Errorf("%s imports the simulator: it is a separate command, never a hot path", f)
			}
		}
	}
}

// AC-2: the table and --json carry the same rows.
func TestRelaySimulateTableAndJSONAgree(t *testing.T) {
	root := simRoot(t, 6, 90)
	table, _, code := simRun(t, "--root", root, "--hard", "200k")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	raw, _, code := simRun(t, "--root", root, "--hard", "200k", "--json")
	if code != 0 {
		t.Fatalf("json exit %d", code)
	}
	var got struct {
		Report struct {
			Sessions int `json:"sessions"`
			Rows     []struct {
				Name     string  `json:"name"`
				DeltaPct float64 `json:"delta_pct"`
				DeltaLo  float64 `json:"delta_lo_pct"`
				DeltaHi  float64 `json:"delta_hi_pct"`
			} `json:"rows"`
		} `json:"report"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, raw)
	}
	if got.Report.Sessions != 6 || len(got.Report.Rows) < 4 || got.Report.Rows[0].Name != "recorded" {
		t.Fatalf("report = %+v", got.Report)
	}
	for _, r := range got.Report.Rows {
		if !strings.Contains(table, r.Name) {
			t.Errorf("the table lacks the row %q:\n%s", r.Name, table)
		}
	}
	if rel := got.Report.Rows[len(got.Report.Rows)-1]; !(rel.DeltaPct < 0 && rel.DeltaHi < 0 && rel.DeltaLo <= rel.DeltaPct) {
		t.Errorf("relay row = %+v, want a saving over the recorded run with an interval below 0", rel)
	}
}

func TestRelaySimulateSweepReportsTheBest(t *testing.T) {
	root := simRoot(t, 6, 90)
	out, _, code := simRun(t, "--root", root, "--sweep", "hard,coldmin")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"sweep hard", "sweep coldmin", "best hard=", "best coldmin="} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	raw, _, _ := simRun(t, "--root", root, "--sweep", "hard", "--json")
	var got struct {
		Sweeps []struct {
			Param string `json:"param"`
			Best  int    `json:"best"`
		} `json:"sweeps"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got.Sweeps) != 1 || got.Sweeps[0].Param != "hard" {
		t.Errorf("json sweeps = %+v (%v)", got.Sweeps, err)
	}
}

func TestRelaySimulateBaselineMovesARowFirst(t *testing.T) {
	root := simRoot(t, 6, 90)
	raw, _, code := simRun(t, "--root", root, "--baseline", "native@267k", "--json")
	var got struct {
		Report struct {
			Rows []struct {
				Name     string  `json:"name"`
				DeltaPct float64 `json:"delta_pct"`
			} `json:"rows"`
		} `json:"report"`
	}
	if code != 0 || json.Unmarshal([]byte(raw), &got) != nil || len(got.Report.Rows) < 2 {
		t.Fatalf("exit %d, out %q", code, raw)
	}
	if first := got.Report.Rows[0]; first.Name != "native@267k" || first.DeltaPct != 0 {
		t.Errorf("first row = %+v, want native@267k as the baseline", first)
	}
	if _, _, code := simRun(t, "--root", root, "--baseline", "nothing"); code == 0 {
		t.Error("an unknown baseline was accepted")
	}
}

func TestRelaySimulateRejectsBadArgs(t *testing.T) {
	for _, args := range [][]string{{"--hard", "lots"}, {"--sweep", "soft"}, {"--since", "soon"}, {"extra"}} {
		var out, errb bytes.Buffer
		err := relaySimulate(args, cmdIO{stdout: &out, stderr: &errb, env: func(string) string { return "" }})
		var u *usageError
		if !errors.As(err, &u) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
}

func TestRelaySimulateWithNoTranscriptsReportsZeroSessions(t *testing.T) {
	out, errs, code := simRun(t, "--root", t.TempDir(), "--json")
	var got struct {
		Report struct {
			Sessions int `json:"sessions"`
		} `json:"report"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &got) != nil || got.Report.Sessions != 0 {
		t.Errorf("exit %d, out %q, err %q: want exit 0 and a report of 0 sessions", code, out, errs)
	}
}

// AC-2: the table of a fixed fixture set, with its seeded intervals.
func TestRelaySimulateGoldenTable(t *testing.T) {
	golden := `sessions 6, requests 555, actual cost $58.03, 95% interval from 1000 resamples
policy                         cost    95% interval     vs recorded  95% interval     relays  compactions
recorded                       $58.03  $56.86 - $59.21  0.0%         0.0% - 0.0%      0       0
native@217k                    $52.09  $50.68 - $54.23  -10.2%       -11.6% - -8.1%   0       13
native@267k                    $53.47  $52.94 - $54.01  -7.9%        -8.8% - -6.9%    0       12
relay hard=200k warm only      $51.63  $51.05 - $52.21  -11.0%       -11.8% - -10.2%  18      0
relay hard=200k cold-min=100k  $51.63  $51.05 - $52.21  -11.0%       -11.8% - -10.2%  18      0
`
	out, _, code := simRun(t, "--root", simRoot(t, 6, 90), "--hard", "200k")
	if code != 0 || out != golden {
		t.Errorf("exit %d, table:\n%s", code, out)
	}
}
