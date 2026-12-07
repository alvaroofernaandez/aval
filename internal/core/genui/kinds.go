// Package genui is the generative UI tool of aval core, served as an MCP
// server over stdio: an agent shows a review, checklist, kanban, form or
// table, core carries it to the desktop and the person's answer comes back as
// the tool result.
package genui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrKind is a call with a kind that is not one of Kinds.
var ErrKind = errors.New("genui: unknown kind")

// ErrPayload is a payload that does not fit its kind's schema.
var ErrPayload = errors.New("genui: invalid payload")

// kind is one of the five panels: the schema of its payload.
type kind struct {
	name     string
	doc      string
	required []string
	arrays   []string // the properties that must be arrays
	props    map[string]any
}

func array(item any) map[string]any { return map[string]any{"type": "array", "items": item} }

var (
	str = map[string]any{"type": "string"}
	obj = func(p map[string]any, req ...string) map[string]any {
		return map[string]any{"type": "object", "properties": p, "required": req}
	}
	text = func(names ...string) map[string]any {
		p := map[string]any{}
		for _, n := range names {
			p[n] = str
		}
		return p
	}
)

// kinds are the five panels, in the order the tool lists them. Anything else
// (charts, canvas, HTML pages) is out of scope.
var kinds = []kind{
	{name: "review", doc: "Changes for the person to approve or reject.", required: []string{"title", "files"}, arrays: []string{"files"},
		props: map[string]any{"title": str, "summary": str, "files": array(obj(text("path", "diff"), "path"))}},
	{name: "checklist", doc: "Steps the person and the agent tick off.", required: []string{"title", "items"}, arrays: []string{"items"},
		props: map[string]any{"title": str, "items": array(obj(map[string]any{"id": str, "text": str, "done": map[string]any{"type": "boolean"}}, "id", "text"))}},
	{name: "kanban", doc: "Cards in columns.", required: []string{"columns"}, arrays: []string{"columns"},
		props: map[string]any{"title": str, "columns": array(obj(map[string]any{"id": str, "title": str, "cards": array(obj(text("id", "title"), "id", "title"))}, "id", "title"))}},
	{name: "form", doc: "Fields the person fills; the answer is an object keyed by field name.", required: []string{"fields"}, arrays: []string{"fields"},
		props: map[string]any{"title": str, "fields": array(obj(map[string]any{"name": str, "label": str, "type": map[string]any{"enum": []string{"text", "bool", "choice"}}, "options": array(str)}, "name", "type"))}},
	{name: "table", doc: "Rows to read, or to pick one from.", required: []string{"columns", "rows"}, arrays: []string{"columns", "rows"},
		props: map[string]any{"title": str, "columns": array(str), "rows": array(array(map[string]any{}))}},
}

// Kinds lists the five kinds.
func Kinds() []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = k.name
	}
	return out
}

func find(name string) (kind, error) {
	for _, k := range kinds {
		if k.name == name {
			return k, nil
		}
	}
	return kind{}, fmt.Errorf("%w %q: the kinds are %s", ErrKind, name, strings.Join(Kinds(), ", "))
}

// Validate checks that payload is a JSON object holding the required
// properties of kind, the array ones as arrays.
func Validate(name string, payload json.RawMessage) error {
	k, err := find(name)
	if err != nil {
		return err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(payload, &m); err != nil {
		return fmt.Errorf("%w: a %s payload is a JSON object", ErrPayload, name)
	}
	for _, r := range k.required {
		if _, ok := m[r]; !ok {
			return fmt.Errorf("%w: a %s needs %q", ErrPayload, name, r)
		}
	}
	for _, a := range k.arrays {
		if len(m[a]) > 0 && m[a][0] != '[' {
			return fmt.Errorf("%w: %q of a %s is an array", ErrPayload, a, name)
		}
	}
	return nil
}

// schema is the JSON schema of the tool's arguments: the kind and its payload.
func schema() map[string]any {
	var one []any
	for _, k := range kinds {
		one = append(one, map[string]any{
			"description": k.name + ": " + k.doc,
			"properties":  map[string]any{"kind": map[string]any{"const": k.name}, "payload": obj(k.props, k.required...)},
		})
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"kind":    map[string]any{"enum": Kinds(), "description": "which panel to show"},
			"payload": map[string]any{"type": "object", "description": "the panel's content; see oneOf for each kind"},
			"id":      map[string]any{"type": "string", "description": "id of a panel shown before, to show it again with new content"},
		},
		"required": []string{"kind", "payload"},
		"oneOf":    one,
	}
}
