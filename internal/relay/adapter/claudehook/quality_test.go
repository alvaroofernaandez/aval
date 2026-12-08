package claudehook

import (
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

func toolLine(name, key, val string) string {
	return `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"` + name + `","input":{"` + key + `":"` + val + `"}}]}}`
}

func TestPostRelay_CountsRereadsAndRepeats(t *testing.T) {
	in := strings.Join([]string{
		toolLine("Read", "file_path", "/r/a.go"),
		toolLine("Edit", "file_path", "/r/b.go"),
		toolLine("Bash", "command", "go test ./..."),
		summary,
		toolLine("Read", "file_path", "/r/a.go"), // reread
		toolLine("Read", "file_path", "/r/new.go"),   // new file
		toolLine("Bash", "command", "go test ./..."), // repeat
		toolLine("Edit", "file_path", "/r/b.go"),     // an edit is not a read
		toolLine("Read", "file_path", "/r/b.go"),     // reread of an edited file
		toolLine("Read", "file_path", "/r/late.go"),  // past the fifth call
	}, "\n")
	got, ok := PostRelay(strings.NewReader(in))
	if want := (Quality{Calls: 5, Rereads: 2, Repeats: 1}); !ok || got != want {
		t.Fatalf("PostRelay = %+v, %v; want %+v", got, ok, want)
	}
}

func TestPostRelay_CapsuleMessageIsABoundary(t *testing.T) {
	capsule := relay.Render(relay.Capsule{FirstPrompt: "Fix it."}, 1000)
	line := `{"type":"user","message":{"role":"user","content":` + quote(capsule) + `}}`
	in := strings.Join([]string{toolLine("Read", "file_path", "/r/a.go"), line, toolLine("Read", "file_path", "/r/a.go")}, "\n")
	got, ok := PostRelay(strings.NewReader(in))
	if want := (Quality{Calls: 1, Rereads: 1}); !ok || got != want {
		t.Fatalf("PostRelay = %+v, %v; want %+v", got, ok, want)
	}
}

func TestPostRelay_NoBoundaryOrNoCallIsNoMetric(t *testing.T) {
	for name, in := range map[string]string{
		"no boundary": toolLine("Read", "file_path", "/r/a.go"),
		"no call":     toolLine("Read", "file_path", "/r/a.go") + "\n" + summary,
		"sidechain":   summary + "\n" + `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/r/x.go"}}]}}`,
	} {
		if q, ok := PostRelay(strings.NewReader(in)); ok {
			t.Errorf("%s: got %+v, want none", name, q)
		}
	}
}
