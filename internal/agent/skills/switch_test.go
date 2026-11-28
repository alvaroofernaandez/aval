package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func settingsOf(t *testing.T, path string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(read(t, path)), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSetOff_OnlySkillOverridesChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	put(t, path, `{"env":{"A":"1"},"hooks":{"Stop":[]},"skillOverrides":{"keep":"name-only"},"model":"opus"}`)
	before := settingsOf(t, path)
	changed, err := SetOff(path, "alpha", true)
	if err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}
	after := settingsOf(t, path)
	ov := after["skillOverrides"].(map[string]any)
	if ov["alpha"] != "off" || ov["keep"] != "name-only" {
		t.Fatalf("overrides %v", ov)
	}
	delete(after, "skillOverrides")
	delete(before, "skillOverrides")
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("other keys changed: %v -> %v", before, after)
	}
	if read(t, path+".aval-skills.bak") == "" {
		t.Fatal("no backup")
	}
}

func TestSetOff_IsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	put(t, path, `{}`)
	if _, err := SetOff(path, "alpha", true); err != nil {
		t.Fatal(err)
	}
	first := read(t, path)
	changed, err := SetOff(path, "alpha", true)
	if err != nil || changed || read(t, path) != first {
		t.Fatalf("second off: changed %v, err %v, file rewritten %v", changed, err, read(t, path) != first)
	}
	if changed, _ := SetOff(path, "alpha", false); !changed {
		t.Fatal("on did not change an off skill")
	}
	if changed, _ := SetOff(path, "alpha", false); changed {
		t.Fatal("second on changed the file")
	}
	if _, has := settingsOf(t, path)["skillOverrides"]; has {
		t.Fatal("an empty skillOverrides stayed behind")
	}
}

func TestSetOff_MissingFileAndBadJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new", "settings.json")
	if changed, err := SetOff(path, "alpha", true); err != nil || !changed {
		t.Fatalf("missing file: changed %v, err %v", changed, err)
	}
	if changed, err := SetOff(filepath.Join(dir, "none.json"), "alpha", false); err != nil || changed {
		t.Fatalf("on without a file: changed %v, err %v", changed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "none.json")); err == nil {
		t.Fatal("on created a file")
	}
	bad := filepath.Join(dir, "bad.json")
	put(t, bad, `{not json`)
	if _, err := SetOff(bad, "alpha", true); err == nil {
		t.Fatal("bad JSON accepted")
	}
	if read(t, bad) != `{not json` {
		t.Fatal("bad JSON was overwritten")
	}
}
