package skills

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CountCalls counts the Skill tool calls in the *.jsonl transcripts under
// roots that are newer than since, by skill name. A root that does not exist
// is empty. A call that appears in more than one transcript (a resumed
// session repeats its history) counts once, by its tool_use id. Transcripts
// are only read.
func CountCalls(roots []string, since time.Time) (map[string]int, error) {
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
				return nil
			}
			return countFile(p, since, seen, counts)
		})
		if err != nil {
			return counts, err
		}
	}
	return counts, nil
}

var skillMarker = []byte(`"name":"Skill"`)

type transcriptLine struct {
	Timestamp time.Time `json:"timestamp"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type toolUse struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input struct {
		Skill string `json:"skill"`
	} `json:"input"`
}

func countFile(path string, since time.Time, seen map[string]bool, counts map[string]int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 256<<10)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 && bytes.Contains(line, skillMarker) {
			countLine(line, since, seen, counts)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// countLine counts the Skill calls of one transcript line; a line that is not
// a message, or has no readable timestamp, counts nothing.
func countLine(line []byte, since time.Time, seen map[string]bool, counts map[string]int) {
	var l transcriptLine
	if json.Unmarshal(line, &l) != nil || l.Timestamp.Before(since) {
		return
	}
	var blocks []toolUse
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		if b.Type != "tool_use" || b.Name != "Skill" || b.Input.Skill == "" || (b.ID != "" && seen[b.ID]) {
			continue
		}
		seen[b.ID] = true
		counts[b.Input.Skill]++
	}
}
