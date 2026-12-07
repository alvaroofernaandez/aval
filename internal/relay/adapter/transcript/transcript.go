// Package transcript reads a runtime's session transcript into the facts the
// capsule and the estimator need. It reads from a byte offset, so the hook
// never rescans a session from the start, and it skips what it cannot read.
package transcript

import (
	"bufio"
	"encoding/json"
	"io"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// Formats of a transcript. A runtime's dialect names one.
const (
	FormatCodex   = "codex"   // rollout JSONL: {"type","payload"} lines
	FormatGeneric = "generic" // JSONL of {"role" or "type"} entries; shape unverified
)

// maxLine bounds one transcript line; a longer one is skipped.
const maxLine = 16 << 20

// Facts is what a transcript says from an offset on.
type Facts struct {
	Prompts []string // the person's requests, oldest first
	Chars   int      // characters read, for the estimator
	Tokens  int      // context tokens of the last provider reading; 0 when none
	Window  int      // the runtime's context window; 0 when unknown
	Next    int64    // the offset to resume from: after the last whole line
}

// Since reads r from offset in the given format (a hookdialect.Format).
func Since(format string, r io.ReaderAt, offset int64) Facts {
	f := Facts{Next: offset}
	sc := bufio.NewScanner(io.NewSectionReader(r, offset, 1<<62))
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	sc.Split(wholeLines)
	for sc.Scan() {
		f.Next += int64(len(sc.Bytes())) + 1
		f.Chars += len(sc.Bytes())
		line(format, sc.Bytes(), &f)
	}
	return f
}

// wholeLines is bufio.ScanLines that leaves a last line with no newline
// unread: it may still be being written.
func wholeLines(data []byte, atEOF bool) (int, []byte, error) {
	for i, b := range data {
		if b == '\n' {
			return i + 1, data[:i], nil
		}
	}
	return 0, nil, nil
}

func line(format string, b []byte, f *Facts) {
	if format == FormatCodex {
		codexLine(b, f)
		return
	}
	genericLine(b, f)
}

// genericLine reads a request from an entry whose role or type is "user" and
// whose text sits in text, content, message or message.content.
func genericLine(b []byte, f *Facts) {
	var e struct {
		Role    string          `json:"role"`
		Type    string          `json:"type"`
		Text    string          `json:"text"`
		Content string          `json:"content"`
		Message json.RawMessage `json:"message"`
	}
	if json.Unmarshal(b, &e) != nil || (e.Role != "user" && e.Type != "user") {
		return
	}
	text := e.Text
	if text == "" {
		text = e.Content
	}
	if text == "" && json.Unmarshal(e.Message, &text) != nil {
		var m struct {
			Content string `json:"content"`
		}
		_ = json.Unmarshal(e.Message, &m)
		text = m.Content
	}
	if relay.IsRequest(text) {
		f.Prompts = append(f.Prompts, text)
	}
}

type codexEntry struct {
	Type    string `json:"type"`
	Payload struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Info    *struct {
			Last struct {
				Total int `json:"total_tokens"`
			} `json:"last_token_usage"`
			Window int `json:"model_context_window"`
		} `json:"info"`
	} `json:"payload"`
}

// codexLine reads the two entries the capsule and the estimator use: the
// person's requests (event_msg user_message) and the token counts.
func codexLine(b []byte, f *Facts) {
	var e codexEntry
	if json.Unmarshal(b, &e) != nil || e.Type != "event_msg" {
		return
	}
	switch p := e.Payload; {
	case p.Type == "user_message" && relay.IsRequest(p.Message):
		f.Prompts = append(f.Prompts, p.Message)
	case p.Type == "token_count" && p.Info != nil:
		f.Tokens, f.Window = p.Info.Last.Total, p.Info.Window
	}
}

// Capsule is the capsule facts of the requests read from the start.
func (f Facts) Capsule() relay.Capsule {
	c := relay.Capsule{}
	if len(f.Prompts) == 0 {
		return c
	}
	c.FirstPrompt = f.Prompts[0]
	if n := len(f.Prompts); n > 1 {
		c.LastPrompt, c.Prompts = f.Prompts[n-1], f.Prompts[1:n-1]
	}
	return c
}
