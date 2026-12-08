package lessons

import (
	"reflect"
	"testing"
)

func TestRenderRoundTripsThroughParseSpec(t *testing.T) {
	in := Spec{
		Paths:    []string{"src/**/*.tsx", `{a,b}/c.go`},
		Commands: []string{`^docker (run|compose)`, `it's "x"`},
		Body:     "line one\n\nline two",
	}
	got, ok := ParseSpec(Render(in))
	if !ok {
		t.Fatal("rendered lesson has no frontmatter")
	}
	if !reflect.DeepEqual(got, in) {
		t.Errorf("round trip = %+v, want %+v", got, in)
	}
	if _, ok := Parse("x", Render(in)); !ok {
		t.Error("Parse must accept a rendered lesson")
	}
}

func TestRenderOmitsEmptySections(t *testing.T) {
	got, _ := ParseSpec(Render(Spec{Commands: []string{"^make"}, Body: "b"}))
	if len(got.Paths) != 0 || len(got.Commands) != 1 {
		t.Errorf("got %+v", got)
	}
}
