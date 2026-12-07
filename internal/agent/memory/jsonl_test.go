package memory

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func seeded(t *testing.T) *Memory {
	t.Helper()
	m := &Memory{}
	for _, o := range []Observation{
		{Project: "p1", Type: "decision", Title: "Multi\nline", Content: "has \"quotes\", a newline\nand ünïcode", TopicKey: "a/b"},
		{Project: "p1", Title: "Plain", Content: "defaults apply"},
		{Project: "p2", Type: "bug", Scope: "personal", Title: "Other project", Content: "kept"},
	} {
		if _, err := m.Save(context.Background(), o); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestJSONLRoundTripIsLossless(t *testing.T) {
	ctx := context.Background()
	src := seeded(t)
	all, _ := src.Export(ctx, "")

	var buf bytes.Buffer
	if err := WriteJSONL(&buf, all); err != nil {
		t.Fatal(err)
	}
	back, err := ReadJSONL(&buf)
	if err != nil {
		t.Fatal(err)
	}
	dst := &Memory{}
	added, err := Import(ctx, dst, back)
	if err != nil || added != len(all) {
		t.Fatalf("Import = %d, %v; want %d, nil", added, err, len(all))
	}
	got, _ := dst.Export(ctx, "")
	wc, wh := Digest(all)
	gc, gh := Digest(got)
	if wc != 3 || gc != wc || gh != wh || wh == "" {
		t.Fatalf("digest after the round trip = %d %q, want %d %q", gc, gh, wc, wh)
	}
}

func TestImportIsIdempotent(t *testing.T) {
	ctx := context.Background()
	all, _ := seeded(t).Export(ctx, "")
	dst := &Memory{}
	if _, err := Import(ctx, dst, all); err != nil {
		t.Fatal(err)
	}
	added, err := Import(ctx, dst, all)
	if err != nil || added != 0 {
		t.Fatalf("second Import = %d, %v; want 0, nil", added, err)
	}
	if got, _ := dst.Export(ctx, ""); len(got) != len(all) {
		t.Fatalf("store holds %d observations after two imports, want %d", len(got), len(all))
	}
}

func TestDigestIgnoresOrderAndIDsButSeesContent(t *testing.T) {
	a := []Observation{{ID: "1", Title: "x", Content: "1"}, {ID: "2", Title: "y", Content: "2"}}
	b := []Observation{{ID: "9", Title: "y", Content: "2"}, {ID: "8", Title: "x", Content: "1"}}
	c := []Observation{{ID: "1", Title: "x", Content: "1"}, {ID: "2", Title: "y", Content: "changed"}}
	_, ha := Digest(a)
	_, hb := Digest(b)
	_, hc := Digest(c)
	if ha != hb {
		t.Fatal("digest depends on order or IDs")
	}
	if ha == hc {
		t.Fatal("digest does not see a changed content")
	}
}

func TestReadJSONLRejectsUnknownStreams(t *testing.T) {
	for name, in := range map[string]string{
		"empty":           "",
		"no header":       `{"title":"x","content":"y"}` + "\n",
		"future version":  `{"aval_memory":2}` + "\n",
		"garbage line":    `{"aval_memory":1}` + "\nnot json\n",
		"missing content": `{"aval_memory":1}` + "\n" + `{"title":"x"}` + "\n",
	} {
		if _, err := ReadJSONL(strings.NewReader(in)); !errors.Is(err, ErrSchema) {
			t.Errorf("%s: error = %v, want ErrSchema", name, err)
		}
	}
}
