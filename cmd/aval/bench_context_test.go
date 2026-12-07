package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/agent/contextport"
)

// halvingFilter is a simulated adapter: it keeps half of what a command prints.
type halvingFilter struct{ contextport.Passthrough }

func (halvingFilter) Name() string    { return "sim" }
func (halvingFilter) Available() bool { return true }
func (halvingFilter) Version() string { return "sim 9.9\n" }
func (h halvingFilter) Filter(ctx context.Context, dir, command string) ([]byte, error) {
	out, err := h.Passthrough.Filter(ctx, dir, command)
	return out[:len(out)/2], err
}

func simContextEnv() contextBenchEnv {
	run := contextport.ExecRunner()
	return contextBenchEnv{
		filter: halvingFilter{contextport.Passthrough{Run: run}},
		run:    run,
		seed:   func(context.Context, contextport.Runner, string) error { return nil },
		corpus: []string{"printf 12345678", "printf abcdefghij"},
	}
}

func TestBenchContextPrintsSavingsAndLatencyPerCommand(t *testing.T) {
	var out bytes.Buffer
	if err := runBenchContextWith([]string{"--runs", "2"}, uiFlags{}, benchIO(&out), simContextEnv()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"sim 9.9", "RAW B", "FILTERED B", "SAVED %", "printf 12345678", "50.0"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("table lacks %q:\n%s", want, out.String())
		}
	}
}

func TestBenchContextJSON(t *testing.T) {
	var out bytes.Buffer
	if err := runBenchContextWith([]string{"--runs", "1", "--json"}, uiFlags{}, benchIO(&out), simContextEnv()); err != nil {
		t.Fatal(err)
	}
	var rep contextport.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if len(rep.Rows) != 2 || rep.Rows[0].RawBytes != 8 || rep.Rows[0].FilteredBytes != 4 {
		t.Errorf("report = %+v", rep)
	}
}

func TestBenchContextBadArgsAreUsageErrors(t *testing.T) {
	for _, args := range [][]string{{"--runs", "0"}, {"extra"}, {"--nope"}} {
		err := runBenchContextWith(args, uiFlags{}, benchIO(&bytes.Buffer{}), simContextEnv())
		var u *usageError
		if !errors.As(err, &u) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
}

func TestBenchRoutesContextToItsOwnReport(t *testing.T) {
	// `aval bench context --nope` is context's usage error, not the hooks' one.
	err := runBench([]string{"context", "--nope"}, uiFlags{}, benchIO(&bytes.Buffer{}))
	var u *usageError
	if !errors.As(err, &u) || !strings.Contains(u.msg, "bench context") {
		t.Fatalf("err = %v, want the usage of aval bench context", err)
	}
}
