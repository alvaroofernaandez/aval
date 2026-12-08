package insights

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
)

// failedCall folds one failed tool call of a session into c.
func failedCall(c *Collector, session, tool, target, text string, at time.Time) {
	id := session + tool + target
	c.Add(transcript.Event{Session: session, Time: at, Role: "assistant", ToolUses: []transcript.ToolUse{{ID: id, Name: tool, Target: target}}})
	c.Add(transcript.Event{Session: session, Time: at, Role: "user", ToolResults: []transcript.ToolResult{{ID: id, IsError: true, Text: text}}})
}

var day = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func TestDraftsNeedEnoughOccurrencesAcrossEnoughSessions(t *testing.T) {
	c := NewCollector()
	failedCall(c, "s1", "Bash", "go test ./...", "Exit code 1", day)
	failedCall(c, "s1", "Bash", "go vet ./...", "Exit code 1", day)
	failedCall(c, "s2", "Bash", "go build", "Exit code 1", day)
	if got := c.Drafts(DefaultThreshold); len(got) != 0 {
		t.Fatalf("3 occurrences in 2 sessions proposed %+v", got)
	}
	failedCall(c, "s3", "Bash", "go build", "Exit code 1", day.Add(time.Hour))
	got := c.Drafts(DefaultThreshold)
	if len(got) != 1 {
		t.Fatalf("drafts = %+v, want one", got)
	}
	d := got[0]
	if d.Key != "error:Bash:exit-nonzero" || d.Name != "insights-bash-exit-nonzero" ||
		!reflect.DeepEqual(d.Commands, []string{`^go\b`}) || len(d.Paths) != 0 ||
		d.Occurrences != 4 || d.Sessions != 3 {
		t.Errorf("draft = %+v", d)
	}
	if len(d.Samples) == 0 || d.Samples[0].Target == "" || d.Samples[0].Session == "" || d.Samples[0].Time.IsZero() {
		t.Errorf("samples = %+v", d.Samples)
	}
}

func TestDraftsDeriveAPathGlobFromEditedFiles(t *testing.T) {
	c := NewCollector()
	for i := 1; i <= 3; i++ {
		failedCall(c, fmt.Sprintf("s%d", i), "Edit", fmt.Sprintf("/r/pkg/f%d.go", i), "String to replace not found", day)
	}
	got := c.Drafts(DefaultThreshold)
	if len(got) != 1 || !reflect.DeepEqual(got[0].Paths, []string{"**/*.go"}) || len(got[0].Commands) != 0 {
		t.Fatalf("drafts = %+v", got)
	}
}

func TestDraftsSkipFindingsWithoutATrigger(t *testing.T) {
	c := NewCollector()
	for i := 1; i <= 3; i++ {
		s := fmt.Sprintf("s%d", i)
		c.Add(transcript.Event{Session: s, Role: "user", Text: "otra vez"})
		failedCall(c, s, "Read", "/r/x.go", "File does not exist.", day)
		failedCall(c, s, "Bash", "", "Exit code 1", day)
	}
	if got := c.Drafts(DefaultThreshold); len(got) != 0 {
		t.Fatalf("drafts = %+v, want none", got)
	}
}
