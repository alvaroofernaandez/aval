package relay

import "testing"

func TestCheckpointNote_NextStepFirstThenLists(t *testing.T) {
	c := Checkpoint{
		NextStep:  "run the migration",
		Decisions: []string{"use sqlite"},
		DeadEnds:  []string{"pgx"},
	}
	want := "Next step: run the migration\n" +
		"Decisions:\n- use sqlite\n" +
		"Dead ends:\n- pgx"
	if got := c.Note(); got != want {
		t.Fatalf("Note() =\n%q\nwant\n%q", got, want)
	}
}

func TestCheckpointNote_EmptyIsEmpty(t *testing.T) {
	if got := (Checkpoint{}).Note(); got != "" {
		t.Fatalf("Note() = %q, want empty", got)
	}
}

func TestGenericProfile_FallsToT4(t *testing.T) {
	if got := TierOf(Generic(true), ModeNativeUI); got != T3 {
		t.Fatalf("generic with MCP = %v, want T3", got)
	}
	if got := TierOf(Generic(false), ModeNativeUI); got != T4 {
		t.Fatalf("generic without MCP = %v, want T4", got)
	}
}
