package run

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const goOut = "ok  \texample.com/a\t0.1s\nok  \texample.com/b\t(cached)\n?   \texample.com/c\t[no test files]\n--- FAIL: TestX (0.00s)\nFAIL\nFAIL\texample.com/d\t0.2s\nFAIL\n"

// call is one Bash call and its result, as two transcript lines.
func call(t *testing.T, id, command string, result any) string {
	t.Helper()
	use, err := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
		map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": command}}}}})
	if err != nil {
		t.Fatal(err)
	}
	res, err := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": []any{
		map[string]any{"type": "tool_result", "tool_use_id": id, "content": result}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(use) + "\n" + string(res) + "\n"
}

func writeTranscript(t *testing.T, dir, name string, mod time.Time, lines ...string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(strings.Join(lines, "")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func TestLastTests(t *testing.T) {
	start := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		files func(t *testing.T, dir string)
		want  Tests
	}{
		{"an unpiped go test counts its packages", func(t *testing.T, dir string) {
			writeTranscript(t, dir, "s.jsonl", start.Add(time.Minute), call(t, "1", "go test ./...", goOut))
		}, Tests{Passed: 2, Total: 3}},
		{"a result given as text blocks counts too", func(t *testing.T, dir string) {
			writeTranscript(t, dir, "s.jsonl", start.Add(time.Minute),
				call(t, "1", "cd x && go test -count=1 ./internal/...", []any{map[string]any{"type": "text", "text": goOut}}))
		}, Tests{Passed: 2, Total: 3}},
		{"a piped go test is skipped and the earlier one stays", func(t *testing.T, dir string) {
			writeTranscript(t, dir, "s.jsonl", start.Add(time.Minute),
				call(t, "1", "go test ./...", goOut),
				call(t, "2", "go test ./... 2>&1 | rg -v '^ok'", "FAIL\texample.com/d\t0.2s\n"))
		}, Tests{Passed: 2, Total: 3}},
		{"a later run with no package line keeps the earlier one", func(t *testing.T, dir string) {
			writeTranscript(t, dir, "s.jsonl", start.Add(time.Minute),
				call(t, "1", "go test ./...", goOut),
				call(t, "2", "go test ./nothing", "no Go files in /x\n"))
		}, Tests{Passed: 2, Total: 3}},
		{"the latest run wins", func(t *testing.T, dir string) {
			writeTranscript(t, dir, "s.jsonl", start.Add(time.Minute),
				call(t, "1", "go test ./...", goOut),
				call(t, "2", "go test ./a", "ok  \texample.com/a\t0.1s\n"))
		}, Tests{Passed: 1, Total: 1}},
		{"the newest session file wins", func(t *testing.T, dir string) {
			writeTranscript(t, dir, "b.jsonl", start.Add(2*time.Minute), call(t, "2", "go test ./a", "ok  \texample.com/a\t0.1s\n"))
			writeTranscript(t, dir, "a.jsonl", start.Add(time.Minute), call(t, "1", "go test ./...", goOut))
		}, Tests{Passed: 1, Total: 1}},
		{"a session from before the run is not read", func(t *testing.T, dir string) {
			writeTranscript(t, dir, "s.jsonl", start.Add(-time.Minute), call(t, "1", "go test ./...", goOut))
		}, Tests{}},
		{"other commands are not test runs", func(t *testing.T, dir string) {
			writeTranscript(t, dir, "s.jsonl", start.Add(time.Minute), call(t, "1", "echo go", goOut), "not json\n")
		}, Tests{}},
		{"no transcript folder records nothing", func(t *testing.T, dir string) {
			if err := os.Remove(dir); err != nil {
				t.Fatal(err)
			}
		}, Tests{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tc.files(t, dir)
			if got := LastTests(dir, start); got != tc.want {
				t.Errorf("LastTests = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// Claude Code names a project dir after the cwd with every character that is
// not a letter or digit replaced by "-", on every OS.
func TestTranscriptDir(t *testing.T) {
	for in, want := range map[string]string{
		"/work/app":                           "-work-app",
		`C:\Users\a.b\my_app`:                 "C--Users-a-b-my-app",
		"/Users/a/aval/.claude/worktrees/x_1": "-Users-a-aval--claude-worktrees-x-1",
	} {
		if got := TranscriptDir("root", in); got != filepath.Join("root", want) {
			t.Errorf("TranscriptDir(%q) = %q, want %q", in, got, filepath.Join("root", want))
		}
	}
}

func appendTranscript(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// A scan reads only what was appended since the last one, and gives what
// LastTests gives on the same transcript.
func TestLastTestsScanReadsOnlyWhatWasAppended(t *testing.T) {
	start := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	p := filepath.Join(dir, "s.jsonl")
	writeTranscript(t, dir, "s.jsonl", start.Add(time.Minute), call(t, "1", "go test ./...", goOut))
	var s testScan
	check := func(step string, want Tests) {
		t.Helper()
		if got := s.scan(dir, start); got != want {
			t.Errorf("%s: scan = %+v, want %+v", step, got, want)
		}
		if got := LastTests(dir, start); got != want {
			t.Errorf("%s: LastTests = %+v, want %+v", step, got, want)
		}
	}
	check("first", Tests{Passed: 2, Total: 3})
	read := s.read

	check("nothing new", Tests{Passed: 2, Total: 3})
	if s.read != read {
		t.Errorf("a scan with nothing new read %d bytes", s.read-read)
	}

	// The result of call 2 comes in two appends: its tool_use was in the part
	// already read, and the result line is half written at first.
	two := strings.SplitAfter(call(t, "2", "go test ./a", "ok  \texample.com/a\t0.1s\n"), "\n")
	appendTranscript(t, p, two[0]+two[1][:10])
	check("half a line", Tests{Passed: 2, Total: 3})
	appendTranscript(t, p, two[1][10:])
	check("the rest of the line", Tests{Passed: 1, Total: 1})
	if want := read + int64(len(two[0])+10+len(two[1])); s.read != want {
		t.Errorf("read %d bytes in all, want %d: each whole line once, the half line again", s.read, want)
	}

	// A file replaced by a shorter one is read from the start.
	writeTranscript(t, dir, "s.jsonl", start.Add(2*time.Minute), call(t, "9", "go test ./...", goOut))
	check("replaced", Tests{Passed: 2, Total: 3})
}
