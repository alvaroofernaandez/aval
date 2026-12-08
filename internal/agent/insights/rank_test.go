package insights

import (
	"reflect"
	"testing"
)

func TestRankOrdersByFrequencyTimesCostWithASuggestionEach(t *testing.T) {
	r := Report{
		Complaints:    []Count{{"te-dije", 2}, {"otra-vez", 1}},
		Errors:        []ToolError{{"Bash", "exit-nonzero", 5}, {"Edit", "edit-no-match", 1}},
		Denials:       []Count{{"guard:secret-read", 1}, {"hook:Stop:Stop", 1}},
		Compactions:   Compactions{Auto: 1},
		Interruptions: 1,
	}
	got := Rank(r)
	var order []string
	for _, f := range got {
		order = append(order, f.Kind+"/"+f.Name)
		if f.Suggestion == "" || f.TurnsLost != f.Count*turnCost(f.Kind, f.Name) || f.TurnsLost == 0 {
			t.Errorf("finding %+v: want a suggestion and turns = count x cost", f)
		}
	}
	want := []string{
		"complaint/te-dije", "error/Bash:exit-nonzero", "compaction/auto", "complaint/otra-vez",
		"denial/guard:secret-read", "denial/hook:Stop:Stop", "error/Edit:edit-no-match", "interruption/user",
	}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v\nwant    %v", order, want)
	}
}

func TestEverySignalAndErrorTypeHasItsOwnSuggestion(t *testing.T) {
	seen := map[string]string{}
	for _, name := range []string{"otra-vez", "te-dije", "no-era-eso", "para", "revierte"} {
		s := suggestion("complaint", name)
		if prev, dup := seen[s]; dup {
			t.Errorf("%s and %s share a suggestion", name, prev)
		}
		seen[s] = name
	}
}

func TestRankIsEmptyForAnEmptyReport(t *testing.T) {
	if got := collect().Ranking; got == nil || len(got) != 0 {
		t.Fatalf("ranking = %#v, want an empty non-nil list", got)
	}
}
