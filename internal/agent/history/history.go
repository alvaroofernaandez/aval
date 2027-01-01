// Package history is a fuzzy search over past Claude Code sessions of every
// project. It keeps a small local index (id, directory, date, first prompt and
// terms per session) rebuilt incrementally by modification time, reads the
// transcripts only through internal/agent/transcript, and prints the command
// that resumes a hit. The index is a cache: deleting it loses nothing.
package history

import (
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
)

// Version is the index format; an index of another version is rebuilt.
const Version = 1

// Root is a directory of transcripts; Name keys its files in the index.
type Root struct {
	Name string
	FS   fs.FS
}

// Session is what the index keeps of one transcript file.
type Session struct {
	Key     string    `json:"key"` // root name + "/" + path of the file
	ID      string    `json:"id"`
	Project string    `json:"project"` // directory name under the root
	Cwd     string    `json:"cwd"`
	Last    time.Time `json:"last"`
	Mod     int64     `json:"mod"` // file modification time, unix nanoseconds
	Size    int64     `json:"size"`
	Prompt  string    `json:"prompt"` // the first prompt, shortened
	Terms   []string  `json:"terms"`
}

// Index is the cache file.
type Index struct {
	Version  int       `json:"version"`
	Sessions []Session `json:"sessions"`
}

// Stats say what an update did.
type Stats struct {
	Scanned int // files read again
	Kept    int // files unchanged since the last index
	Removed int // files gone since the last index
}

// Build brings prev up to date with roots, reading only the files that are
// new or whose modification time or size changed. A file it cannot read is
// left out and tried again on the next build. Subagent transcripts are no
// sessions and are left out. redact, when not nil, masks
// credentials in every prompt before the excerpt and the terms are kept.
func Build(prev Index, roots []Root, redact func(string) string) (Index, Stats) {
	old := map[string]Session{}
	if prev.Version == Version {
		for _, s := range prev.Sessions {
			old[s.Key] = s
		}
	}
	out := Index{Version: Version}
	var st Stats
	for _, r := range roots {
		_ = fs.WalkDir(r.FS, ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && d.Name() == "subagents" {
				return fs.SkipDir // Claude Code cannot resume a subagent
			}
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			key := r.Name + "/" + p
			prevS, had := old[key]
			delete(old, key)
			if had && prevS.Mod == info.ModTime().UnixNano() && prevS.Size == info.Size() {
				out.Sessions = append(out.Sessions, prevS)
				st.Kept++
				return nil
			}
			if s, ok := indexFile(r.FS, p, key, info, redact); ok {
				out.Sessions = append(out.Sessions, s)
				st.Scanned++
			}
			return nil
		})
	}
	st.Removed = len(old)
	sort.Slice(out.Sessions, func(i, j int) bool { return out.Sessions[i].Key < out.Sessions[j].Key })
	return out, st
}

// indexFile reads one transcript through the shared reader and keeps its
// summary: directory, last activity, first prompt and the terms of every prompt.
func indexFile(fsys fs.FS, p, key string, info fs.FileInfo, redact func(string) string) (Session, bool) {
	s := Session{Key: key, Mod: info.ModTime().UnixNano(), Size: info.Size()}
	seen := map[string]bool{}
	_, err := transcript.ScanFile(fsys, p, transcript.Options{}, func(e transcript.Event) {
		s.ID, s.Project = e.Session, e.Project
		if s.Cwd == "" {
			s.Cwd = e.Cwd
		}
		if e.Time.After(s.Last) {
			s.Last = e.Time
		}
		if e.Role != "user" || skipPrompt(e.Text) {
			return
		}
		text := e.Text
		if redact != nil {
			text = redact(text) // before anything is shortened, split or stored
		}
		if s.Prompt == "" {
			s.Prompt = shorten(text)
		}
		s.Terms = addTerms(s.Terms, seen, text)
	})
	if err != nil {
		return Session{}, false
	}
	if s.ID == "" { // no event at all: the file name still names the session
		s.ID = strings.TrimSuffix(path.Base(p), ".jsonl")
	}
	if s.Last.IsZero() {
		s.Last = info.ModTime()
	}
	return s, true
}
