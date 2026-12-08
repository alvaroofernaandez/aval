package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

const qualityTranscript = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/r/a.go"}}]}}
{"type":"user","isCompactSummary":true,"message":{"role":"user","content":"summary"}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/r/a.go"}}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}
`

// runQualityHook runs a relay hook over a transcript with one relay boundary.
func runQualityHook(t *testing.T, state, hook string) {
	t.Helper()
	dir := t.TempDir()
	tr := filepath.Join(dir, "t.jsonl")
	writeFile(t, tr, qualityTranscript)
	in, _ := json.Marshal(map[string]string{"session_id": "s1", "cwd": dir, "transcript_path": tr, "reason": "logout"})
	env := map[string]string{"XDG_STATE_HOME": state, "AVAL_RELAY": "1"}
	if err := runHook([]string{hook}, cmdIO{stdin: bytes.NewReader(in), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, env: func(k string) string { return env[k] }}); err != nil {
		t.Fatal(err)
	}
}

func TestRelayHook_SessionEndRecordsPostRelayQuality(t *testing.T) {
	state := t.TempDir()
	runQualityHook(t, state, "relay-sessionend")
	metrics, err := statefs.Store{Dir: filepath.Join(state, "aval", "relay")}.ReadMetrics()
	if err != nil || len(metrics) != 1 {
		t.Fatalf("metrics %+v (%v), want one line", metrics, err)
	}
	m := metrics[0]
	if want := (statefs.QualityStats{Calls: 2, Rereads: 1}); m.Trigger != "quality" || m.Session != "s1" || m.Quality == nil || *m.Quality != want {
		t.Fatalf("metric %+v, want a quality line for s1 with %+v", m, want)
	}
}

func TestRelayLog_ShowsPostRelayQuality(t *testing.T) {
	state := t.TempDir()
	runQualityHook(t, state, "relay-sessionend")
	r := runIn(t, map[string]string{"XDG_STATE_HOME": state, "AVAL_NO_UPDATE_CHECK": "1", "AVAL_LANG": "en"}, "", "relay", "log")
	if r.code != 0 || !strings.Contains(r.stdout, "2 tool calls after a relay: 1 files re-read, 0 commands repeated") {
		t.Fatalf("exit %d, stdout %q, want the quality detail", r.code, r.stdout)
	}
}
