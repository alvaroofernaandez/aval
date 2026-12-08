package claudehook

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// qualityInput is a hook input for a transcript with one relay boundary
// followed by one reread.
func qualityInput(t *testing.T, event, extra string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.jsonl")
	lines := []string{toolLine("Read", "file_path", "/r/a.go"), summary, toolLine("Read", "file_path", "/r/a.go")}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return `{"session_id":"s1","cwd":"/work/repo","transcript_path":` + quote(path) + `,"hook_event_name":"` + event + `"` + extra + `}`
}

type seenQuality struct {
	session string
	q       Quality
	n       int
}

func (s *seenQuality) put(session string, q Quality) { s.session, s.q, s.n = session, q, s.n+1 }

func TestPreCompact_ReportsPostRelayQuality(t *testing.T) {
	var seen seenQuality
	opt := opts()
	opt.Quality = seen.put
	PreCompact(strings.NewReader(qualityInput(t, "PreCompact", `,"trigger":"auto"`)), io.Discard, opt)
	if want := (Quality{Calls: 1, Rereads: 1}); seen.n != 1 || seen.session != "s1" || seen.q != want {
		t.Fatalf("got %+v, want one report of %+v for s1", seen, want)
	}
}

func TestSessionEnd_ReportsPostRelayQualityForAnyReason(t *testing.T) {
	var seen seenQuality
	opt := opts()
	opt.Quality = seen.put
	SessionEnd(strings.NewReader(qualityInput(t, "SessionEnd", `,"reason":"logout"`)), opt)
	if seen.n != 1 || seen.q.Rereads != 1 {
		t.Fatalf("got %+v, want one report with one reread", seen)
	}
}

func TestQuality_PausedRepoReportsNothing(t *testing.T) {
	var seen seenQuality
	opt := opts()
	opt.Quality = seen.put
	opt.Paused = func(string) bool { return true }
	PreCompact(strings.NewReader(qualityInput(t, "PreCompact", "")), io.Discard, opt)
	SessionEnd(strings.NewReader(qualityInput(t, "SessionEnd", "")), opt)
	if seen.n != 0 {
		t.Fatalf("a paused repository reported %+v", seen)
	}
}
