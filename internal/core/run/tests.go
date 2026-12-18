package run

import (
	"bufio"
	"bytes"
	"encoding/json"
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
	var last Tests
	for _, f := range files {
		scanTests(f.path, &last)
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

// scanTests reads one transcript and sets last to each test run it finds.
func scanTests(path string, last *Tests) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	runs := map[string]bool{} // the ids of the Bash calls that run go test
	br := bufio.NewReader(f)
	for {
		line, err := br.ReadBytes('\n')
		if bytes.Contains(line, []byte(`"tool_`)) {
			var l struct {
				Message struct{ Content json.RawMessage } `json:"message"`
			}
			var blocks []block
			if json.Unmarshal(line, &l) == nil && json.Unmarshal(l.Message.Content, &blocks) == nil {
				for _, b := range blocks {
					switch {
					case b.Type == "tool_use" && b.Name == "Bash" && isTestRun(b.Input.Command):
						runs[b.ID] = true
					case b.Type == "tool_result" && runs[b.ToolUseID]:
						if t := countTests(resultText(b.Content)); t.Total > 0 {
							*last = t
						}
					}
				}
			}
		}
		if err != nil { // io.EOF included
			return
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
