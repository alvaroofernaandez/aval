package transcript

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func scan(t *testing.T, fsys fs.FS, opt Options) ([]Event, Stats) {
	t.Helper()
	var evs []Event
	st, err := Scan(fsys, opt, func(e Event) { evs = append(evs, e) })
	if err != nil {
		t.Fatal(err)
	}
	return evs, st
}

func one(name, body string) fstest.MapFS {
	return fstest.MapFS{name: {Data: []byte(body)}}
}

func TestScanNormalizesEvents(t *testing.T) {
	body := strings.Join([]string{
		`{"type":"user","timestamp":"2026-12-01T10:00:00Z","message":{"role":"user","content":"te dije que no"}}`,
		`{"type":"user","timestamp":"2026-12-01T10:00:01Z","message":{"role":"user","content":[{"type":"text","text":"hola"},{"type":"text","text":"mundo"}]}}`,
		`{"type":"assistant","timestamp":"2026-12-01T10:00:02Z","message":{"role":"assistant","content":[{"type":"text","text":"x"},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}},{"type":"tool_use","id":"t2","name":"Skill","input":{"skill":"aval-tdd"}}]}}`,
		`{"type":"user","timestamp":"2026-12-01T10:00:03Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"Exit code 1"}]}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-12-01T10:00:04Z","compactMetadata":{"trigger":"auto"}}`,
		`{"type":"attachment","timestamp":"2026-12-01T10:00:05Z","attachment":{"type":"hook_blocking_error","hookName":"Stop","hookEvent":"Stop"}}`,
	}, "\n") + "\n"
	evs, st := scan(t, one("proj-a/s1.jsonl", body), Options{})
	if len(evs) != 6 || st.Files != 1 || st.Corrupt != 0 {
		t.Fatalf("events=%d stats=%+v", len(evs), st)
	}
	if e := evs[0]; e.Text != "te dije que no" || e.Role != "user" || e.Project != "proj-a" || e.Session != "s1" {
		t.Errorf("string prompt: %+v", e)
	}
	if evs[1].Text != "hola\nmundo" {
		t.Errorf("block prompt: %q", evs[1].Text)
	}
	if u := evs[2].ToolUses; len(u) != 2 || u[0] != (ToolUse{ID: "t1", Name: "Bash", Target: "ls"}) || u[1].Skill != "aval-tdd" {
		t.Errorf("tool uses: %+v", u)
	}
	if r := evs[3].ToolResults; len(r) != 1 || !r[0].IsError || r[0].ID != "t1" || r[0].Text != "Exit code 1" || evs[3].Text != "" {
		t.Errorf("tool results: %+v text=%q", r, evs[3].Text)
	}
	if evs[4].Compaction != "auto" || evs[5].HookBlock != "Stop:Stop" {
		t.Errorf("compaction=%q hook=%q", evs[4].Compaction, evs[5].HookBlock)
	}
	if !evs[0].Time.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("time: %v", evs[0].Time)
	}
}

func TestScanSkipsAndCountsCorruptLines(t *testing.T) {
	body := "{\"type\":\"user\",\"message\":{\"role\":\"user\",\"content\":\"ok\"}}\n" +
		"{\"type\":\"user\",\"message\":{\"role\":\"user\",\"cont\n" + // truncated
		"not json at all\n" +
		"{\"type\":\"user\",\"message\":{\"role\":\"user\",\"content\":\"tool_use\"}x}\n" + // marker, bad JSON
		"\n" +
		"{\"type\":\"user\",\"message\":{\"role\":\"user\",\"content\":\"last\"}}" // no final newline
	evs, st := scan(t, one("p/s.jsonl", body), Options{})
	if len(evs) != 2 || st.Corrupt != 3 {
		t.Fatalf("events=%d stats=%+v", len(evs), st)
	}
}

func TestScanFilters(t *testing.T) {
	fsys := fstest.MapFS{
		"alpha/a.jsonl": {Data: []byte(`{"type":"user","timestamp":"2026-11-01T00:00:00Z","message":{"role":"user","content":"old"}}` + "\n" +
			`{"type":"user","timestamp":"2026-12-01T00:00:00Z","message":{"role":"user","content":"new"}}` + "\n")},
		"beta/b.jsonl":   {Data: []byte(`{"type":"user","timestamp":"2026-12-02T00:00:00Z","message":{"role":"user","content":"other"}}` + "\n")},
		"beta/notes.txt": {Data: []byte("ignored")},
	}
	since := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	evs, _ := scan(t, fsys, Options{Since: since, Project: "alph"})
	if len(evs) != 1 || evs[0].Text != "new" {
		t.Fatalf("got %+v", evs)
	}
}

func TestScanSkipsOversizedLinesAndKeepsGoing(t *testing.T) {
	big := `{"type":"user","message":{"role":"user","content":"` + strings.Repeat("a", MaxLine+10) + `"}}`
	body := big + "\n" + `{"type":"user","message":{"role":"user","content":"after"}}` + "\n"
	evs, st := scan(t, one("p/s.jsonl", body), Options{})
	if len(evs) != 1 || evs[0].Text != "after" || st.Skipped != 1 {
		t.Fatalf("events=%+v stats=%+v", evs, st)
	}
}

func TestScanCapsText(t *testing.T) {
	body := `{"type":"user","message":{"role":"user","content":"` + strings.Repeat("a", MaxText*2) + `"}}` + "\n"
	evs, _ := scan(t, one("p/s.jsonl", body), Options{})
	if len(evs) != 1 || len(evs[0].Text) != MaxText {
		t.Fatalf("events=%d", len(evs))
	}
}

func TestScanPropagatesWalkError(t *testing.T) {
	boom := errors.New("boom")
	_, err := Scan(failFS{boom}, Options{}, func(Event) {})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

type failFS struct{ err error }

func (f failFS) Open(string) (fs.File, error) { return nil, f.err }

func TestScanCarriesCwd(t *testing.T) {
	body := `{"type":"user","cwd":"/work/app","timestamp":"2026-12-01T10:00:00Z","message":{"role":"user","content":"hi"}}` + "\n"
	evs, _ := scan(t, one("proj-a/s1.jsonl", body), Options{})
	if len(evs) != 1 || evs[0].Cwd != "/work/app" {
		t.Fatalf("events: %+v", evs)
	}
}

func TestScanFileReadsOnlyThatFile(t *testing.T) {
	line := func(txt string) string {
		return `{"type":"user","timestamp":"2026-12-01T10:00:00Z","message":{"role":"user","content":"` + txt + `"}}` + "\n"
	}
	fsys := fstest.MapFS{"proj-a/s1.jsonl": {Data: []byte(line("one"))}, "proj-b/s2.jsonl": {Data: []byte(line("two"))}}
	var evs []Event
	st, err := ScanFile(fsys, "proj-b/s2.jsonl", Options{}, func(e Event) { evs = append(evs, e) })
	if err != nil {
		t.Fatal(err)
	}
	if st.Files != 1 || len(evs) != 1 || evs[0].Text != "two" || evs[0].Project != "proj-b" || evs[0].Session != "s2" {
		t.Fatalf("stats=%+v events=%+v", st, evs)
	}
	if _, err := ScanFile(fsys, "nope/x.jsonl", Options{}, func(Event) {}); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
}
