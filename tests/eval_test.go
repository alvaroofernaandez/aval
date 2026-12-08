package tests

import (
	"encoding/json"
	"testing"
)

// `aval eval` through the real binary: the default suite replays real hook
// payloads against the real `aval hook` subcommands and every scenario holds.
func TestEvalDefaultSuiteThroughTheRealBinary(t *testing.T) {
	t.Parallel()
	r := run(repo, isoEnv(t.TempDir()), "", avalBin(t), "eval", "--json")
	if r.Code != 0 {
		t.Fatalf("aval eval exited %d:\n%s", r.Code, r.Out())
	}
	var rep struct{ Passed, Failed, Skipped int }
	if err := json.Unmarshal([]byte(r.Stdout), &rep); err != nil {
		t.Fatalf("aval eval --json is not JSON: %v\n%s", err, r.Out())
	}
	if rep.Failed != 0 || rep.Skipped != 0 || rep.Passed == 0 {
		t.Fatalf("report = %+v, want every scenario passed", rep)
	}
}
