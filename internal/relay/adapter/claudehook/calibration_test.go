package claudehook

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	turnFloor = `{"type":"assistant","message":{"model":"opus","usage":{"input_tokens":10,"cache_creation_input_tokens":40,"cache_read_input_tokens":50}}}`
	turnLast  = `{"type":"assistant","message":{"model":"opus","usage":{"input_tokens":20,"cache_creation_input_tokens":80,"cache_read_input_tokens":200}}}`
	userLine  = `{"type":"user","message":{"role":"user","content":"hello there"}}`
	sideLine  = `{"type":"user","isSidechain":true,"message":{"role":"user","content":"sub-agent"}}`
	summary   = `{"type":"user","isCompactSummary":true,"message":{"role":"user","content":"summary"}}`
)

func TestObserve_FloorCharsAndExact(t *testing.T) {
	in := strings.Join([]string{turnFloor, userLine, sideLine, turnLast}, "\n") + "\n"
	got, ok := Observe(strings.NewReader(in))
	want := Observation{Model: "opus", Floor: 100, Chars: len(userLine), Exact: 300}
	if !ok || got != want {
		t.Fatalf("Observe = %+v, %v; want %+v", got, ok, want)
	}
}

func TestObserve_StartsAfterTheLastSummary(t *testing.T) {
	in := strings.Join([]string{turnFloor, userLine, turnLast, summary, turnFloor, userLine, userLine, turnLast}, "\n")
	got, ok := Observe(strings.NewReader(in))
	if !ok || got.Chars != 2*len(userLine) {
		t.Fatalf("Observe = %+v, %v; want chars %d", got, ok, 2*len(userLine))
	}
}

func TestObserve_OneTurnIsNoObservation(t *testing.T) {
	if _, ok := Observe(strings.NewReader(turnFloor + "\n" + userLine)); ok {
		t.Fatal("one turn gave an observation")
	}
}

type fakeCalibration struct{ ratios map[string]float64 }

func (f *fakeCalibration) ReadCalibration() (map[string]float64, error) { return f.ratios, nil }
func (f *fakeCalibration) WriteCalibration(r map[string]float64) error {
	f.ratios = r
	return nil
}

// requestOf is a user line of exactly size bytes.
func requestOf(size int) string {
	const frame = `{"type":"user","message":{"role":"user","content":""}}`
	return strings.Replace(frame, `""`, `"`+strings.Repeat("x", size-len(frame)+2)+`"`, 1)
}

// preCompactInput writes a transcript of the floor turn, req and the last
// turn, and returns the PreCompact input that names it.
func preCompactInput(t *testing.T, req string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join([]string{turnFloor, req, turnLast}, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return `{"session_id":"s","cwd":"/work/repo","transcript_path":` + quote(path) + `,"hook_event_name":"PreCompact","trigger":"auto"}`
}

func TestPreCompact_WritesCalibration(t *testing.T) {
	// floor 100 + 1750 bytes / 1.75 = 1100 estimated tokens against 300 exact.
	cal := &fakeCalibration{}
	opt := opts()
	opt.Calibration = cal
	PreCompact(strings.NewReader(preCompactInput(t, requestOf(1750))), io.Discard, opt)
	if got, want := cal.ratios["opus"], 300.0/1100; math.Abs(got-want) > 0.001 {
		t.Fatalf("ratio %v, want %v", got, want)
	}
}

func TestPreCompact_PausedWritesNoCalibration(t *testing.T) {
	cal := &fakeCalibration{}
	opt := opts()
	opt.Calibration = cal
	opt.Paused = func(string) bool { return true }
	PreCompact(strings.NewReader(preCompactInput(t, requestOf(100))), io.Discard, opt)
	if len(cal.ratios) != 0 {
		t.Fatalf("a paused repository was calibrated: %v", cal.ratios)
	}
}
