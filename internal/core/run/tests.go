package run

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Tests is what the agent's last test run gave, in Go packages: a package
// passes on its `ok` line and fails on its `FAIL` line. Zero is no run.
type Tests struct {
	Passed int `json:"passed"`
	Total  int `json:"total"`
}

// TranscriptDir is the folder under root (~/.claude/projects) where Claude Code
// writes the transcripts of an agent working in path: every byte of path that
// is not a letter or a digit becomes '-'.
func TranscriptDir(root, path string) string {
	b := []byte(path)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			b[i] = '-'
		}
	}
	return filepath.Join(root, string(b))
}

// LastTests is the result of the last `go test` the agent ran in the
// transcripts of dir changed since since, oldest file first. A command with a
// pipe is skipped, because a filter cuts the lines that are counted, and so is
// a result with no package line. A folder that cannot be read records nothing.
func LastTests(dir string, since time.Time) Tests {
	return new(testScan).scan(dir, since)
}

// testScan is LastTests over the same folder again and again: it keeps a
// cursor per transcript and reads only what was appended since the last scan.
type testScan struct {
	files map[string]*cursor // one per transcript a run touched: few, and gone with the Track that holds it
	read  int64              // bytes read from transcripts, for tests
}

// cursor is how far one transcript was read.
type cursor struct {
	file os.FileInfo     // the file read, to notice a replaced one
	off  int64           // the end of the last whole line read
	runs map[string]bool // the ids of the Bash calls that run go test
	last Tests
}

func (s *testScan) scan(dir string, since time.Time) Tests {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Tests{}
	}
	type file struct {
		path string
		mod  time.Time
	}
	var files []file
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".jsonl" {
			continue
		}
		if info, err := e.Info(); err == nil && !info.ModTime().Before(since) {
			files = append(files, file{filepath.Join(dir, e.Name()), info.ModTime()})
		}
	}
	slices.SortStableFunc(files, func(a, b file) int { return a.mod.Compare(b.mod) })
	if s.files == nil {
		s.files = map[string]*cursor{}
	}
	var last Tests
	for _, f := range files {
		c := s.files[f.path]
		if c == nil {
			c = &cursor{}
			s.files[f.path] = c
		}
		s.read += c.advance(f.path)
		if c.last != (Tests{}) {
			last = c.last
		}
	}
	return last
}

// block is one item of a transcript message's content.
type block struct {
	Type      string                   `json:"type"`
	ID        string                   `json:"id"`
	Name      string                   `json:"name"`
	Input     struct{ Command string } `json:"input"`
	ToolUseID string                   `json:"tool_use_id"`
	Content   json.RawMessage          `json:"content"`
}

// advance reads the whole lines of path appended since the last call and sets
// last to each test run it finds; it returns the bytes read. A file that
// shrank or is another file is read from the start.
func (c *cursor) advance(path string) (n int64) {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0
	}
	// Transcripts are append-only: an in-place rewrite as long or longer is not detected.
	if c.file == nil || !os.SameFile(c.file, info) || info.Size() < c.off {
		*c = cursor{}
	}
	c.file = info
	if c.runs == nil {
		c.runs = map[string]bool{}
	}
	if _, err := f.Seek(c.off, io.SeekStart); err != nil {
		return 0
	}
	br := bufio.NewReader(f)
	for {
		line, err := br.ReadBytes('\n')
		n += int64(len(line))
		if err != nil { // io.EOF included: a line without its newline is read again next time
			return n
		}
		c.off += int64(len(line))
		c.line(line)
	}
}

// line records what one transcript line says about go test runs.
func (c *cursor) line(line []byte) {
	if !bytes.Contains(line, []byte(`"tool_`)) {
		return
	}
	var l struct {
		Message struct{ Content json.RawMessage } `json:"message"`
	}
	var blocks []block
	if json.Unmarshal(line, &l) != nil || json.Unmarshal(l.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		switch {
		case b.Type == "tool_use" && b.Name == "Bash" && isTestRun(b.Input.Command):
			c.runs[b.ID] = true
		case b.Type == "tool_result" && c.runs[b.ToolUseID]:
			if t := countTests(resultText(b.Content)); t.Total > 0 {
				c.last = t
			}
		}
	}
}

// isTestRun is a command that runs go test with its whole output.
func isTestRun(cmd string) bool {
	return strings.Contains(cmd, "go test") && !strings.Contains(strings.ReplaceAll(cmd, "||", ""), "|")
}

// resultText is a tool result's content: a string or a list of text blocks.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct{ Text string }
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var sb strings.Builder
	for _, p := range parts {
		sb.WriteString(p.Text)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// countTests counts the package lines of go test's output.
func countTests(out string) Tests {
	var t Tests
	for line := range strings.Lines(out) {
		switch {
		case strings.HasPrefix(line, "ok  \t"):
			t.Passed++
			t.Total++
		case strings.HasPrefix(line, "FAIL\t"):
			t.Total++
		}
	}
	return t
}
