package hookdialect

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const foreign = `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo mine"}]}]},"other":1}`

// installed names, per runtime, a config layout to start from.
func seed(d Dialect) []byte {
	switch d.Config.Layout {
	case LayoutTOML:
		return []byte("model = \"k\"\n")
	case LayoutCopilot:
		return nil
	}
	return []byte(foreign)
}

func withConfig() map[string]Dialect {
	out := map[string]Dialect{}
	for n, d := range All {
		if d.Config.Layout != LayoutNone {
			out[n] = d
		}
	}
	return out
}

func TestMerge_AddsOurHooksOnceAndKeepsTheRest(t *testing.T) {
	cfgs := withConfig()
	if len(cfgs) != 7 {
		t.Fatalf("%d runtimes install hooks, want 7", len(cfgs))
	}
	for n, d := range cfgs {
		once, err := d.Merge(seed(d), "linux")
		if err != nil || !strings.Contains(string(once), "hook relay "+n+" ") {
			t.Fatalf("%s: merge = %q, %v; want our entries", n, once, err)
		}
		twice, err := d.Merge(once, "linux")
		if err != nil || !bytes.Equal(once, twice) {
			t.Errorf("%s: a second merge changed the file:\n%s\n--\n%s", n, once, twice)
		}
		if s := seed(d); s != nil && !bytes.Contains(once, []byte("mine")) && d.Config.Layout != LayoutTOML {
			t.Errorf("%s: the merge dropped a foreign entry:\n%s", n, once)
		}
	}
}

func TestStrip_LeavesOnlyWhatIsNotOurs(t *testing.T) {
	for n, d := range withConfig() {
		merged, _ := d.Merge(seed(d), "linux")
		got, err := d.Strip(merged)
		if err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		if bytes.Contains(got, []byte("hook relay")) {
			t.Errorf("%s: still ours after strip:\n%s", n, got)
		}
		if s := seed(d); s == nil {
			if got != nil {
				t.Errorf("%s: a file that was only ours must be left empty, got %q", n, got)
			}
		} else if d.Config.Layout != LayoutTOML && !bytes.Contains(got, []byte("mine")) {
			t.Errorf("%s: strip dropped a foreign entry:\n%s", n, got)
		}
	}
}

func TestMerge_WindowsCommand(t *testing.T) {
	var m struct {
		Hooks map[string][]struct {
			Hooks []struct{ Command, CommandWindows string } `json:"hooks"`
		} `json:"hooks"`
	}
	d := All["codex"]
	out, _ := d.Merge(nil, "linux")
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	h := m.Hooks["SessionStart"][0].Hooks[0]
	if h.CommandWindows != "aval hook relay codex SessionStart" || strings.HasPrefix(h.Command, "aval ") {
		t.Errorf("codex entry = %+v, want a shell command and a plain commandWindows", h)
	}
	flat, _ := All["cursor"].Merge(nil, "windows")
	if !strings.Contains(string(flat), `"command": "aval hook relay cursor stop"`) {
		t.Errorf("cursor on windows must use the plain command:\n%s", flat)
	}
}
