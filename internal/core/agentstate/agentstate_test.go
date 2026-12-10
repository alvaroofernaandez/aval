package agentstate

import (
	"reflect"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func TestRecordReturnsTheTransition(t *testing.T) {
	tr := NewTracker()
	first := tr.Record("t1", "working", t0)
	second := tr.Record("t1", "blocked", t0.Add(time.Minute))
	if want := (Transition{To: "working", At: t0}); first != want {
		t.Errorf("first = %+v, want %+v", first, want)
	}
	if want := (Transition{From: "working", To: "blocked", At: t0.Add(time.Minute)}); second != want {
		t.Errorf("second = %+v, want %+v", second, want)
	}
}

func TestOrderPutsBlockedFirst(t *testing.T) {
	tr := NewTracker()
	tr.Record("t1", "working", t0)
	tr.Record("t2", "working", t0)
	tr.Record("t2", "blocked", t0.Add(time.Minute))
	tr.Record("t3", "idle", t0)
	tr.Record("t4", "done", t0)
	var got []string
	for _, a := range tr.Order() {
		got = append(got, a.ID+":"+a.State)
	}
	want := []string{"t2:blocked", "t4:done", "t1:working", "t3:idle"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestOrderBreaksTiesByLongestWaiting(t *testing.T) {
	tr := NewTracker()
	tr.Record("t2", "blocked", t0.Add(time.Minute))
	tr.Record("t1", "blocked", t0.Add(2*time.Minute))
	tr.Record("t3", "blocked", t0.Add(time.Minute))
	var got []string
	for _, a := range tr.Order() {
		got = append(got, a.ID)
	}
	if want := []string{"t2", "t3", "t1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestForgetDropsTheAgent(t *testing.T) {
	tr := NewTracker()
	tr.Record("t1", "blocked", t0)
	tr.Forget("t1")
	if got := tr.Order(); len(got) != 0 {
		t.Errorf("order = %v, want none", got)
	}
}

func TestToolOfReadsTheToolOfAnApproveMessage(t *testing.T) {
	for msg, want := range map[string]string{
		"approve Bash: touch probe.txt": "Bash",
		"approve Edit:":                 "Edit",
		"trust this folder":             "",
		"approve this thing: now":       "",
		"approve Bash":                  "",
		"":                              "",
	} {
		if got := ToolOf(msg); got != want {
			t.Errorf("ToolOf(%q) = %q, want %q", msg, got, want)
		}
	}
}
