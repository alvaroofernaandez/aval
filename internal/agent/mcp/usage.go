package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var mcpMarker = []byte(`"name":"mcp__`)

// CountCalls counts the mcp__<server>__<tool> calls in the *.jsonl
// transcripts under roots newer than since, by the server part of the tool
// name. A root that does not exist is empty; a call repeated by a resumed
// session counts once, by its tool_use id. Transcripts are only read.
//
// This walks the transcripts the way skills.CountCalls does: the architecture
// rules keep leaf packages from sharing code, so the reader is not shared.
func CountCalls(roots []string, since time.Time) (map[string]int, error) {
	counts, seen := map[string]int{}, map[string]bool{}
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

func countFile(path string, since time.Time, seen map[string]bool, counts map[string]int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 256<<10)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 && bytes.Contains(line, mcpMarker) {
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

func countLine(line []byte, since time.Time, seen map[string]bool, counts map[string]int) {
	var l struct {
		Timestamp time.Time `json:"timestamp"`
		Message   struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &l) != nil || l.Timestamp.Before(since) {
		return
	}
	var blocks []struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		server, ok := serverOf(b.Name)
		if b.Type != "tool_use" || !ok || (b.ID != "" && seen[b.ID]) {
			continue
		}
		seen[b.ID] = true
		counts[server]++
	}
}

// serverOf is the server part of mcp__<server>__<tool>.
func serverOf(tool string) (string, bool) {
	rest, ok := strings.CutPrefix(tool, "mcp__")
	if !ok {
		return "", false
	}
	server, _, ok := strings.Cut(rest, "__")
	return server, ok && server != ""
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// normalise is how Claude Code writes a server name inside a tool name.
func normalise(name string) string { return unsafeName.ReplaceAllString(name, "_") }

// CallsFor is the number of calls recorded for the server.
func CallsFor(counts map[string]int, s Server) int { return counts[normalise(s.Name)] }
