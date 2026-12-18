package main

import (
	"runtime"

	"encoding/json"
	"github.com/alvaroofernaandez/aval/internal/core/config"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

const boundaryCommit = `{"version":1,"tokens":150000,"turn":{"reply":"Committed.","tools":[{"tool":"Bash","input":{"command":"git commit -m x"}}]}}`

func boundary(t *testing.T, env map[string]string, stdin string) relay.BoundaryAnswer {
	t.Helper()
	r := runIn(t, env, stdin, "relay", "boundary")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	var a relay.BoundaryAnswer
	if err := json.Unmarshal([]byte(r.stdout), &a); err != nil {
		t.Fatalf("stdout is not an answer: %q (%v)", r.stdout, err)
	}
	return a
}

func TestRelayBoundary_ClearsOnACommitAboveTheThreshold(t *testing.T) {
	env := map[string]string{"XDG_STATE_HOME": t.TempDir(), "AVAL_RELAY": "1"}
	a := boundary(t, env, boundaryCommit)
	if a.Action != relay.AnswerClear || a.Reason != "commit" || !strings.Contains(a.Text, "Committed.") {
		t.Fatalf("got %+v, want clear for commit with the reply", a)
	}
}

func TestRelayBoundary_NoneWhenItMustNotClear(t *testing.T) {
	state := t.TempDir()
	store := statefs.Store{Dir: filepath.Join(state, "aval", "relay"), Alive: func(int, int64) bool { return false }}
	if err := store.Prepare("relay-abc", statefs.Entry{Trigger: "auto", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, stdin, reason string
		env                 map[string]string
	}{
		{"relay off", boundaryCommit, relay.ReasonDisabled, map[string]string{"XDG_STATE_HOME": t.TempDir()}},
		{"AVAL_RELAY=0", boundaryCommit, relay.ReasonDisabled, map[string]string{"XDG_STATE_HOME": t.TempDir(), "AVAL_RELAY": "0"}},
		{"not json", "nope", relay.ReasonMalformed, map[string]string{"XDG_STATE_HOME": t.TempDir(), "AVAL_RELAY": "1"}},
		{"empty stdin", "", relay.ReasonMalformed, map[string]string{"XDG_STATE_HOME": t.TempDir(), "AVAL_RELAY": "1"}},
		{"below the threshold", strings.Replace(boundaryCommit, "150000", "5000", 1), relay.ReasonBelowThreshold, map[string]string{"XDG_STATE_HOME": t.TempDir(), "AVAL_RELAY": "1"}},
		{"a relay just happened", boundaryCommit, reasonRecent, map[string]string{"XDG_STATE_HOME": state, "AVAL_RELAY": "1"}},
	} {
		if a := boundary(t, c.env, c.stdin); a.Action != relay.AnswerNone || a.Reason != c.reason || a.Text != "" {
			t.Errorf("%s: got %+v, want none/%s", c.name, a, c.reason)
		}
	}
}

func TestRelayBoundary_ThresholdFromTheEnvironment(t *testing.T) {
	small := strings.Replace(boundaryCommit, "150000", "5000", 1)
	env := map[string]string{"XDG_STATE_HOME": t.TempDir(), "AVAL_RELAY": "1", "AVAL_RELAY_BOUNDARY_TOKENS": "4000"}
	if a := boundary(t, env, small); a.Action != relay.AnswerClear {
		t.Fatalf("got %+v, want clear with the threshold at 4000", a)
	}
	env["AVAL_RELAY_BOUNDARY_TOKENS"] = "junk"
	if a := boundary(t, env, small); a.Action != relay.AnswerNone {
		t.Fatalf("got %+v, want none: junk keeps the default threshold", a)
	}
}

func TestRelayBoundary_AsksForANoteOnlyWhenOnAndClearing(t *testing.T) {
	base := func() map[string]string { return map[string]string{"XDG_STATE_HOME": t.TempDir(), "AVAL_RELAY": "1"} }
	on := base()
	on["AVAL_RELAY_NOTE"] = "1"
	if a := boundary(t, on, boundaryCommit); a.Action != relay.AnswerClear || a.NotePrompt != relay.NotePrompt {
		t.Errorf("note on: got %+v, want a clear carrying the note prompt", a)
	}
	if a := boundary(t, base(), boundaryCommit); a.Action != relay.AnswerClear || a.NotePrompt != "" {
		t.Errorf("note off by default: got %+v, want a clear without a note", a)
	}
	small := strings.Replace(boundaryCommit, "150000", "5000", 1)
	if a := boundary(t, on, small); a.Action != relay.AnswerNone || a.NotePrompt != "" {
		t.Errorf("no clear: got %+v, want no note", a)
	}
	limited := strings.Replace(boundaryCommit, `"tokens":150000`, `"tokens":150000,"rate_pct":96`, 1)
	if a := boundary(t, on, limited); a.Action != relay.AnswerClear || a.NotePrompt != "" {
		t.Errorf("rate limit near: got %+v, want a clear without a note", a)
	}
}

func TestRelayBoundary_ALogsTheClearItAnswers(t *testing.T) {
	state := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": state, "AVAL_RELAY": "1"}
	if a := boundary(t, env, boundaryCommit); a.Action != relay.AnswerClear {
		t.Fatalf("got %+v, want clear", a)
	}
	store := statefs.Store{Dir: filepath.Join(state, "aval", "relay")}
	metrics, err := store.ReadMetrics()
	if err != nil {
		t.Fatal(err)
	}
	if len(metrics) != 1 || metrics[0].Trigger != relay.TriggerBoundaryCommit || metrics[0].Action != relay.AnswerClear || metrics[0].Before != 150000 {
		t.Fatalf("metrics %+v, want one boundary/clear entry holding 150000 tokens", metrics)
	}
}

func TestRelayBoundary_NothingIsLoggedWhenItDoesNotClear(t *testing.T) {
	state := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": state, "AVAL_RELAY": "1"}
	boundary(t, env, strings.Replace(boundaryCommit, "150000", "5000", 1))
	store := statefs.Store{Dir: filepath.Join(state, "aval", "relay")}
	if metrics, err := store.ReadMetrics(); err != nil || len(metrics) != 0 {
		t.Fatalf("metrics %+v (%v), want none", metrics, err)
	}
}

func TestRelayNote_TheSwitchReachesTheNextBoundaryWithoutAReEnable(t *testing.T) {
	home := t.TempDir()
	vars := withHomeVars(map[string]string{"HOME": home, "AVAL_RELAY": "1"})
	for _, tc := range []struct {
		arg    string
		prompt bool
	}{{"on", true}, {"off", false}} {
		if r := runIn(t, vars, "", "relay", "note", tc.arg); r.code != 0 {
			t.Fatalf("relay note %s: exit %d, stderr %q", tc.arg, r.code, r.stderr)
		}
		if a := boundary(t, vars, boundaryCommit); (a.NotePrompt != "") != tc.prompt {
			t.Errorf("after note %s: NotePrompt %q, want prompt %v", tc.arg, a.NotePrompt, tc.prompt)
		}
		if st := relayStatusJSON(t, vars); st.Note != tc.arg {
			t.Errorf("after note %s: status note %q", tc.arg, st.Note)
		}
		f, _, err := config.Load(config.Path(envMap(vars), home, runtime.GOOS))
		if err != nil {
			t.Fatal(err)
		}
		if v, _ := f.Get("relay.note"); v != tc.arg {
			t.Errorf("after note %s: config relay.note %q", tc.arg, v)
		}
	}
	if r := runIn(t, vars, "", "relay", "note", "maybe"); r.code == 0 {
		t.Error("relay note maybe: want a usage error")
	}
}

func TestRelayStatus_NoteIsOffOnAFreshConfig(t *testing.T) {
	if st := relayStatusJSON(t, withHomeVars(map[string]string{"HOME": t.TempDir()})); st.Note != "off" {
		t.Errorf("note %q, want off", st.Note)
	}
}

func relayStatusJSON(t *testing.T, vars map[string]string) relayStatus {
	t.Helper()
	r := runIn(t, vars, "", "relay", "status", "--json")
	var st relayStatus
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &st) != nil {
		t.Fatalf("relay status --json: exit %d, %q", r.code, r.stdout)
	}
	return st
}
