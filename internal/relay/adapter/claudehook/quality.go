package claudehook

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
)

// Quality is the post-relay proxy of one relay boundary: what the model did
// in its first tool calls once the context was replaced.
type Quality struct {
	Calls   int // tool calls looked at, at most QualityCalls
	Rereads int // Read calls of a file already read or edited
	Repeats int // Bash commands already run
}

// QualityCalls is how many tool calls after a relay the proxies look at.
const QualityCalls = 5

// quality reports the proxies of the last relay boundary of h's transcript.
func (o Options) quality(h input) {
	if o.Quality == nil || h.TranscriptPath == "" || (o.Paused != nil && o.Paused(h.CWD)) {
		return
	}
	f, err := os.Open(h.TranscriptPath)
	if err != nil {
		return
	}
	defer f.Close()
	if q, ok := PostRelay(f); ok {
		o.Quality(h.SessionID, q)
	}
}

// PostRelay reads a transcript and returns the proxies of its last relay
// boundary: a native compaction summary or a capsule message. ok is false
// when it has none or no tool call followed it. The boundary shapes are the
// ones recorded on 2.1.331; whether a mod replace leaves one is unverified.
func PostRelay(r io.Reader) (Quality, bool) {
	t := &qualityTracker{files: map[string]bool{}, cmds: map[string]bool{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	for sc.Scan() {
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.IsSidechain {
			continue
		}
		text, blocks := content(e.Message.Content)
		if e.Summary || (e.Type == "user" && !e.IsMeta && isCapsule(text)) {
			t.q, t.boundary = Quality{}, true
			continue
		}
		for _, b := range blocks {
			if b.Type == "tool_use" {
				t.add(b)
			}
		}
	}
	return t.q, t.boundary && t.q.Calls > 0
}

// qualityTracker remembers the files and commands seen so far and counts the
// proxies once a boundary has passed.
type qualityTracker struct {
	q           Quality
	boundary    bool
	files, cmds map[string]bool
}

func (t *qualityTracker) add(b block) {
	if t.boundary && t.q.Calls < QualityCalls {
		t.q.Calls++
		if b.Name == "Read" && t.files[b.Input.FilePath] {
			t.q.Rereads++
		}
		if b.Name == "Bash" && t.cmds[b.Input.Command] {
			t.q.Repeats++
		}
	}
	switch {
	case b.Name == "Bash" && b.Input.Command != "":
		t.cmds[b.Input.Command] = true
	case b.Input.FilePath != "" && (b.Name == "Read" || editTools[b.Name]):
		t.files[b.Input.FilePath] = true
	}
}
