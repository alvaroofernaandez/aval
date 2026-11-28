package mcp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func readMap(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	d := json.NewDecoder(bytesReader(b))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func disabled(m map[string]any, proj, key string) []any {
	p, _ := m["projects"].(map[string]any)
	e, _ := p[proj].(map[string]any)
	l, _ := e[key].([]any)
	return l
}

func TestSwitchOffThenOnTouchesOnlyTheEnablementList(t *testing.T) {
	home, proj := machine(t)
	cfg := filepath.Join(home, ".claude.json")
	before := readMap(t, cfg)

	changed, err := Switch(home, proj, "context7", true)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	after := readMap(t, cfg)
	if got := disabled(after, proj, "disabledMcpServers"); !reflect.DeepEqual(got, []any{"off-one", "context7"}) {
		t.Fatalf("disabledMcpServers = %v", got)
	}
	// Everything else is byte-for-byte the same structure.
	norm := func(m map[string]any) map[string]any {
		c := map[string]any{}
		for k, v := range m {
			c[k] = v
		}
		p := map[string]any{}
		for k, v := range c["projects"].(map[string]any) {
			e := map[string]any{}
			for ek, ev := range v.(map[string]any) {
				if ek != "disabledMcpServers" {
					e[ek] = ev
				}
			}
			p[k] = e
		}
		c["projects"] = p
		return c
	}
	if !reflect.DeepEqual(norm(before), norm(after)) {
		t.Fatalf("something besides the enablement list changed:\nbefore %v\nafter  %v", norm(before), norm(after))
	}
	if _, err := os.Stat(cfg + ".aval-mcp.bak"); err != nil {
		t.Fatalf("no backup: %v", err)
	}

	if changed, err := Switch(home, proj, "context7", true); err != nil || changed {
		t.Fatalf("second off must be a no-op: changed=%v err=%v", changed, err)
	}
	if changed, err := Switch(home, proj, "context7", false); err != nil || !changed {
		t.Fatalf("on: changed=%v err=%v", changed, err)
	}
	if got := disabled(readMap(t, cfg), proj, "disabledMcpServers"); !reflect.DeepEqual(got, []any{"off-one"}) {
		t.Fatalf("after on: %v", got)
	}
	if changed, _ := Switch(home, proj, "context7", false); changed {
		t.Fatal("second on must be a no-op")
	}
}

func TestSwitchProjectServerUsesTheMcpjsonList(t *testing.T) {
	home, proj := machine(t)
	if changed, err := Switch(home, proj, "proj-on", true); err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if got := disabled(readMap(t, filepath.Join(home, ".claude.json")), proj, "disabledMcpjsonServers"); !reflect.DeepEqual(got, []any{"proj-off", "proj-on"}) {
		t.Fatalf("got %v", got)
	}
}

func TestSwitchKeepsLargeNumbersExact(t *testing.T) {
	home, proj := t.TempDir(), t.TempDir()
	write(t, filepath.Join(home, ".claude.json"), `{"big": 12345678901234567890, "mcpServers": {"a": {"command": "x"}}}`)
	if _, err := Switch(home, proj, "a", true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(home, ".claude.json"))
	if !containsAny(string(b), "12345678901234567890") {
		t.Fatalf("number rewritten: %s", b)
	}
}

func TestSwitchRefusals(t *testing.T) {
	home, proj := machine(t)
	if _, err := Switch(home, proj, "nope", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := Switch(home, proj, "claude.ai Gmail", true); !errors.Is(err, ErrConnector) {
		t.Errorf("connector: %v", err)
	}
	bad := t.TempDir()
	write(t, filepath.Join(bad, ".claude.json"), `{broken`)
	if _, err := Switch(bad, proj, "x", true); err == nil {
		t.Error("invalid JSON must be an error, and must not be overwritten")
	}
	if b, _ := os.ReadFile(filepath.Join(bad, ".claude.json")); string(b) != `{broken` {
		t.Errorf("the broken file was touched: %s", b)
	}
}
