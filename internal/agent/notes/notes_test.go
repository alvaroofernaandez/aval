package notes

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

func day(d int) time.Time { return now.AddDate(0, 0, -d) }

func all(string) bool { return true }

func TestParseFormatRoundTrip(t *testing.T) {
	ns := []Note{
		{Date: day(1), Kind: "gotcha", Text: "windows needs an absolute TMPDIR", Evidence: "tests/guard_test.go"},
		{Date: day(0), Kind: "next", Text: "F5 real stores in CI"},
	}
	got := Parse(Format(ns))
	if fmt.Sprint(got) != fmt.Sprint(ns) {
		t.Fatalf("round trip:\n got %v\nwant %v", got, ns)
	}
}

func TestParseSkipsForeignLines(t *testing.T) {
	got := Parse([]byte("# notes\n\n- not a note\n- [2026-12-01] next: ship\n"))
	if len(got) != 1 || got[0].Text != "ship" {
		t.Fatalf("got %v", got)
	}
}

func TestNewRejectsUnknownKindAndEmptyText(t *testing.T) {
	if _, err := New(now, "idea", "x", ""); !errors.Is(err, ErrKind) {
		t.Fatalf("kind: err = %v, want ErrKind", err)
	}
	if _, err := New(now, "next", "  ", ""); !errors.Is(err, ErrEmpty) {
		t.Fatalf("empty: err = %v, want ErrEmpty", err)
	}
	if _, err := New(now, "next", "a\nb", ""); !errors.Is(err, ErrEmpty) {
		t.Fatalf("multiline: err = %v, want ErrEmpty", err)
	}
}

func TestPruneDropsOldAndMissingEvidence(t *testing.T) {
	ns := []Note{
		{Date: day(61), Kind: "decision", Text: "old"},
		{Date: day(60), Kind: "decision", Text: "edge"},
		{Date: day(1), Kind: "gotcha", Text: "gone", Evidence: "deleted.go"},
		{Date: day(1), Kind: "gotcha", Text: "kept", Evidence: "here.go"},
	}
	got := Prune(ns, now, func(p string) bool { return p == "here.go" })
	if fmt.Sprint(texts(got)) != "[edge kept]" {
		t.Fatalf("got %v", texts(got))
	}
}

func TestPruneCapsCountKeepingNewest(t *testing.T) {
	var ns []Note
	for i := 0; i < MaxEntries+1; i++ {
		ns = append(ns, Note{Date: now, Kind: "next", Text: fmt.Sprint("n", i)})
	}
	got := Prune(ns, now, all)
	if len(got) != MaxEntries || got[0].Text != "n1" {
		t.Fatalf("len %d, first %q", len(got), got[0].Text)
	}
}

func TestPruneCapsBytes(t *testing.T) {
	long := strings.Repeat("x", 300)
	var ns []Note
	for i := 0; i < 10; i++ {
		ns = append(ns, Note{Date: now, Kind: "next", Text: long})
	}
	got := Prune(ns, now, all)
	if n := len(Format(got)); n > MaxBytes || len(got) == 0 {
		t.Fatalf("%d notes, %d bytes", len(got), n)
	}
}

func TestRenderOrdersByKind(t *testing.T) {
	ns := []Note{
		{Date: day(2), Kind: "decision", Text: "d"},
		{Date: day(1), Kind: "gotcha", Text: "g"},
		{Date: day(0), Kind: "next", Text: "n"},
	}
	got := Render(ns)
	if i, j, k := strings.Index(got, "next: n"), strings.Index(got, "gotcha: g"), strings.Index(got, "decision: d"); !(i >= 0 && i < j && j < k) {
		t.Fatalf("order wrong:\n%s", got)
	}
	if Render(nil) != "" {
		t.Fatal("no notes must render nothing")
	}
}

func texts(ns []Note) []string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Text)
	}
	return out
}
