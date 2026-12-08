package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

// A native compaction leaves the learned ratio of its model in the relay
// state, which `aval relay doctor` reads for drift.
func TestRelayHook_PreCompactCalibratesStore(t *testing.T) {
	state, dir := t.TempDir(), t.TempDir()
	tr := filepath.Join(dir, "t.jsonl")
	writeFile(t, tr, `{"type":"assistant","message":{"model":"opus","usage":{"input_tokens":1000}}}
{"type":"user","message":{"role":"user","content":"a request"}}
{"type":"assistant","message":{"model":"opus","usage":{"input_tokens":2000}}}
`)
	in, _ := json.Marshal(map[string]string{"session_id": "s", "cwd": dir, "transcript_path": tr, "trigger": "auto"})
	env := map[string]string{"XDG_STATE_HOME": state, "AVAL_RELAY": "1"}
	err := runHook([]string{"relay-precompact"}, cmdIO{stdin: bytes.NewReader(in), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, env: func(k string) string { return env[k] }})
	if err != nil {
		t.Fatal(err)
	}
	store := statefs.Store{Dir: filepath.Join(state, "aval", "relay")}
	ratios, err := store.ReadCalibration()
	if err != nil {
		t.Fatal(err)
	}
	if r := ratios["opus"]; r < 1.9 || r > 2.0 {
		t.Fatalf("ratio %v, want about 2 (2000 exact over about 1000 estimated)", r)
	}
}
