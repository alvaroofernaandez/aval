package insights

import (
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
)

func user(text string) transcript.Event { return transcript.Event{Role: "user", Text: text} }

func result(id, text string) transcript.Event {
	return transcript.Event{Role: "user", ToolResults: []transcript.ToolResult{{ID: id, IsError: true, Text: text}}}
}

func use(id, name string) transcript.Event {
	return transcript.Event{Role: "assistant", ToolUses: []transcript.ToolUse{{ID: id, Name: name}}}
}

func TestMarkUnusedListsInstalledSkillsWithoutInvocations(t *testing.T) {
	r := Report{Skills: []Count{{"aval-tdd", 2}, {"plug:review", 1}}}
	r.MarkUnused([]string{"zeta", "aval-tdd", "review", "alpha", "bad name", "alpha"})
	if want := []string{"alpha", "other", "zeta"}; !reflect.DeepEqual(r.UnusedSkills, want) {
		t.Errorf("unused = %+v, want %+v", r.UnusedSkills, want)
	}
	var empty Report
	empty.MarkUnused(nil)
	if empty.UnusedSkills == nil || len(empty.UnusedSkills) != 0 {
		t.Errorf("no installed skills must give an empty list, got %#v", empty.UnusedSkills)
	}
}

func collect(evs ...transcript.Event) Report {
	c := NewCollector()
	for _, e := range evs {
		c.Add(e)
	}
	return c.Report()
}

func TestComplaintSignalsAreCountedByName(t *testing.T) {
	r := collect(
		user("Te dije que no tocaras eso"),
		user("otra vez el mismo fallo"),
		user("otra vez, otra vez"), // one prompt counts a signal once
		user("NO ERA ESO, revierte"),
		user("Para."),
		user("para qué sirve esto"), // "para" only when it is the whole message
		user("<system-reminder>otra vez</system-reminder>"),
	)
	want := []Count{{"otra-vez", 2}, {"no-era-eso", 1}, {"para", 1}, {"revierte", 1}, {"te-dije", 1}}
	if !reflect.DeepEqual(r.Complaints, want) {
		t.Fatalf("complaints = %+v, want %+v", r.Complaints, want)
	}
}

func TestToolErrorsAreGroupedByToolAndType(t *testing.T) {
	r := collect(
		use("a", "Bash"), result("a", "Exit code 1\nboom"),
		use("b", "Bash"), result("b", "Exit code 2"),
		use("c", "Edit"), result("c", "<tool_use_error>String to replace not found in file.</tool_use_error>"),
		use("d", "Read"), result("d", "File does not exist."),
		result("zz", "something odd"), // result of an unseen call
	)
	want := []ToolError{
		{"Bash", "exit-nonzero", 2},
		{"Edit", "edit-no-match", 1},
		{"Read", "file-not-found", 1},
		{"unknown", "other", 1},
	}
	if !reflect.DeepEqual(r.Errors, want) {
		t.Fatalf("errors = %+v, want %+v", r.Errors, want)
	}
}

func TestDenialsAreCountedByRuleAndNotAsErrors(t *testing.T) {
	deny := "PreToolUse:Bash hook error: aval guard blocked this command (secret-read: reading SSH keys). Command: cat ~/.ssh/id"
	r := collect(
		use("a", "Bash"), result("a", deny),
		use("b", "Bash"), result("b", deny),
		use("c", "Bash"), result("c", "PreToolUse:Bash hook error: aval guard blocked this command (env-dump: printing the environment)"),
		transcript.Event{Role: "attachment", HookBlock: "Stop:Stop"},
	)
	want := []Count{{"guard:secret-read", 2}, {"guard:env-dump", 1}, {"hook:Stop:Stop", 1}}
	if !reflect.DeepEqual(r.Denials, want) {
		t.Fatalf("denials = %+v, want %+v", r.Denials, want)
	}
	if len(r.Errors) != 0 {
		t.Fatalf("a denial is not an error: %+v", r.Errors)
	}
}

func TestSkillsCompactionsAndInterruptions(t *testing.T) {
	skill := func(n string) transcript.Event {
		return transcript.Event{Role: "assistant", ToolUses: []transcript.ToolUse{{ID: "s", Name: "Skill", Skill: n}}}
	}
	r := collect(
		skill("aval-tdd"), skill("aval-tdd"), skill("aval-pr"),
		transcript.Event{Compaction: "auto"}, transcript.Event{Compaction: "manual"}, transcript.Event{Compaction: "auto"},
		transcript.Event{Compaction: "weird"},
		user("[Request interrupted by user]"), user("[Request interrupted by user for tool use]"),
	)
	if want := []Count{{"aval-tdd", 2}, {"aval-pr", 1}}; !reflect.DeepEqual(r.Skills, want) {
		t.Errorf("skills = %+v", r.Skills)
	}
	if want := (Compactions{Auto: 2, Manual: 1, Other: 1}); r.Compactions != want {
		t.Errorf("compactions = %+v", r.Compactions)
	}
	if r.Interruptions != 2 || len(r.Complaints) != 0 {
		t.Errorf("interruptions = %d complaints = %+v", r.Interruptions, r.Complaints)
	}
}

func TestNamesAreSanitized(t *testing.T) {
	r := collect(use("a", "Bash with free text"), result("a", "Exit code 1"))
	if len(r.Errors) != 1 || r.Errors[0].Tool != "other" {
		t.Fatalf("errors = %+v", r.Errors)
	}
}

const secret = "planted-canary-text"

func TestCollectCountsCorruptLinesAndLeaksNoContent(t *testing.T) {
	body := strings.Join([]string{
		`{"type":"user","message":{"role":"user","content":"te dije que no ` + secret + `"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"cat ` + secret + `"}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"Exit code 1 ` + secret + `"}]}}`,
		`{"type":"user","message":{"role":"user","cont`,
	}, "\n") + "\n"
	r, err := Collect(fstest.MapFS{"proj/s.jsonl": {Data: []byte(body)}}, transcript.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Scan.Corrupt != 1 || r.Scan.Files != 1 {
		t.Errorf("scan = %+v", r.Scan)
	}
	if len(r.Complaints) != 1 || len(r.Errors) != 1 || r.Errors[0].Tool != "Bash" {
		t.Errorf("report = %+v", r)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{secret, "te dije que no", "cat "} {
		if strings.Contains(string(b), leak) {
			t.Errorf("report leaks %q: %s", leak, b)
		}
	}
}

func TestCollectPropagatesReadError(t *testing.T) {
	boom := errors.New("boom")
	if _, err := Collect(failFS{boom}, transcript.Options{}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

type failFS struct{ err error }

func (f failFS) Open(string) (fs.File, error) { return nil, f.err }
