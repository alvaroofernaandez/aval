package genui_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/genui"
)

func TestTheFiveKinds(t *testing.T) {
	want := []string{"review", "checklist", "kanban", "form", "table"}
	if got := genui.Kinds(); !slices.Equal(got, want) {
		t.Errorf("Kinds() = %v, want %v", got, want)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name, kind, payload string
		want                error
	}{
		{"a form", "form", `{"fields":[{"name":"a","type":"text"}]}`, nil},
		{"a table", "table", `{"columns":["a"],"rows":[["1"]]}`, nil},
		{"a review", "review", `{"title":"t","files":[]}`, nil},
		{"an unknown kind", "chart", `{}`, genui.ErrKind},
		{"a missing property", "kanban", `{}`, genui.ErrPayload},
		{"a non-array property", "checklist", `{"title":"t","items":"x"}`, genui.ErrPayload},
		{"a non-object payload", "form", `[1]`, genui.ErrPayload},
	}
	for _, c := range cases {
		if err := genui.Validate(c.kind, json.RawMessage(c.payload)); !errors.Is(err, c.want) {
			t.Errorf("%s: Validate = %v, want %v", c.name, err, c.want)
		}
	}
}
