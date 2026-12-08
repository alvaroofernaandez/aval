package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
)

// Scan streams every *.jsonl under fsys to fn, in path order. Files older than
// opt.Since (by modification time) are not opened. Memory is one line at a time.
func Scan(fsys fs.FS, opt Options, fn func(Event)) (Stats, error) {
	var st Stats
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		fst, err := scanPath(fsys, p, d, opt, fn)
		st.Files += fst.Files
		st.Lines += fst.Lines
		st.Corrupt += fst.Corrupt
		st.Skipped += fst.Skipped
		return err
	})
	return st, err
}

// ScanFile streams one transcript, named by its path under fsys, to fn. It
// applies the same filters as Scan; a file they exclude reads as zero Stats.
func ScanFile(fsys fs.FS, p string, opt Options, fn func(Event)) (Stats, error) {
	info, err := fs.Stat(fsys, p)
	if err != nil {
		return Stats{}, err
	}
	return scanPath(fsys, p, fs.FileInfoToDirEntry(info), opt, fn)
}

func scanPath(fsys fs.FS, p string, d fs.DirEntry, opt Options, fn func(Event)) (Stats, error) {
	var st Stats
	project := ""
	if dir := path.Dir(p); dir != "." {
		project = strings.SplitN(dir, "/", 2)[0]
	}
	if opt.Project != "" && !strings.Contains(project, opt.Project) {
		return st, nil
	}
	if !opt.Since.IsZero() {
		if info, ierr := d.Info(); ierr == nil && !info.ModTime().IsZero() && info.ModTime().Before(opt.Since) {
			return st, nil
		}
	}
	f, err := fsys.Open(p)
	if err != nil {
		return st, err
	}
	defer f.Close()
	st.Files++
	base := Event{Project: project, Session: strings.TrimSuffix(path.Base(p), ".jsonl")}
	return st, scanFile(f, base, opt, fn, &st)
}

func scanFile(r io.Reader, base Event, opt Options, fn func(Event), st *Stats) error {
	br := bufio.NewReaderSize(r, 256<<10)
	var long []byte // a line longer than the buffer, assembled
	dropping := false
	for {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			switch {
			case dropping:
			case len(long)+len(line) > MaxLine:
				dropping, long = true, nil
			default:
				long = append(long, line...)
			}
			continue
		}
		dropping = dropping || len(long)+len(line) > MaxLine
		switch {
		case dropping:
			long = nil
			st.Skipped++
			dropping = false
		case long != nil:
			line, long = append(long, line...), nil
			fallthrough
		default:
			if t := bytes.TrimSpace(line); len(t) > 0 {
				st.Lines++
				parseLine(t, base, opt, fn, st)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

var markers = [][]byte{
	[]byte(`"type":"user"`), []byte(`"type":"tool_use"`),
	[]byte(`compact_boundary`), []byte(`hook_blocking_error`),
}

type rawLine struct {
	Type            string `json:"type"`
	Cwd             string `json:"cwd"`
	Subtype         string `json:"subtype"`
	Timestamp       string `json:"timestamp"`
	CompactMetadata struct {
		Trigger string `json:"trigger"`
	} `json:"compactMetadata"`
	Attachment struct {
		Type      string `json:"type"`
		HookName  string `json:"hookName"`
		HookEvent string `json:"hookEvent"`
	} `json:"attachment"`
	Message struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type rawBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
	Input     rawInput        `json:"input"`
}

type rawInput struct {
	Skill        string `json:"skill"`
	Command      string `json:"command"`
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
}

// parseLine turns one line into an event. A line that holds none of the
// markers costs one scan, not a parse; it is still corrupt when it is not a
// whole JSON object (a truncated write).
func parseLine(b []byte, base Event, opt Options, fn func(Event), st *Stats) {
	relevant := false
	for _, m := range markers {
		if bytes.Contains(b, m) {
			relevant = true
			break
		}
	}
	if !relevant {
		if b[0] != '{' || b[len(b)-1] != '}' {
			st.Corrupt++
		}
		return
	}
	var l rawLine
	if err := json.Unmarshal(b, &l); err != nil {
		st.Corrupt++
		return
	}
	e := base
	e.Role = l.Type
	e.Cwd = l.Cwd
	if t, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil {
		e.Time = t
		if t.Before(opt.Since) {
			return
		}
	}
	switch {
	case l.Subtype == "compact_boundary":
		e.Compaction = l.CompactMetadata.Trigger
		if e.Compaction == "" {
			e.Compaction = "unknown"
		}
	case l.Attachment.Type == "hook_blocking_error":
		e.HookBlock = l.Attachment.HookEvent + ":" + l.Attachment.HookName
	case len(l.Message.Content) > 0:
		fillMessage(&e, l.Message.Content)
	default:
		return
	}
	fn(e)
}

func fillMessage(e *Event, content json.RawMessage) {
	if content[0] == '"' {
		var s string
		if json.Unmarshal(content, &s) == nil {
			e.Text = capText(s)
		}
		return
	}
	var blocks []rawBlock
	if json.Unmarshal(content, &blocks) != nil {
		return
	}
	var text []string
	for _, bl := range blocks {
		switch bl.Type {
		case "text":
			text = append(text, bl.Text)
		case "tool_use":
			e.ToolUses = append(e.ToolUses, ToolUse{ID: bl.ID, Name: bl.Name, Skill: bl.Input.Skill, Target: capText(bl.Input.target())})
		case "tool_result":
			e.ToolResults = append(e.ToolResults, ToolResult{ID: bl.ToolUseID, IsError: bl.IsError, Text: resultText(bl.Content)})
		}
	}
	if e.Role == "user" {
		e.Text = capText(strings.Join(text, "\n"))
	}
}

// target is what a call acts on: a Bash command, else the file it edits.
func (in rawInput) target() string {
	for _, v := range []string{in.Command, in.FilePath, in.NotebookPath} {
		if v != "" {
			return v
		}
	}
	return ""
}

// resultText is a tool result's content: a string, or blocks with text.
func resultText(c json.RawMessage) string {
	if len(c) == 0 {
		return ""
	}
	if c[0] == '"' {
		var s string
		_ = json.Unmarshal(c, &s)
		return capText(s)
	}
	var blocks []rawBlock
	if json.Unmarshal(c, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, bl := range blocks {
		parts = append(parts, bl.Text)
	}
	return capText(strings.Join(parts, "\n"))
}

func capText(s string) string {
	if len(s) > MaxText {
		return s[:MaxText]
	}
	return s
}
