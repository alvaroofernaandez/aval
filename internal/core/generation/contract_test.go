package generation_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/generation"
)

// The compatibility fixture is today's on-disk format, pinned in
// testdata/contract-v1 (docs/contract.md, "Generations"). Never regenerate it
// to make a test pass: a failure here means the code can no longer read a
// store an earlier aval wrote, which needs a migration and the deprecation
// policy first.
const (
	fixtureOld = "gen-972e4bfc2c38b2e1" // built 2026-12-01, pinned
	fixtureNew = "gen-fa18a2633a7c6718" // built 2026-12-02, active
)

// fixtureHome copies the pinned store into a fresh home as ~/.aval.
func fixtureHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	src := filepath.Join("testdata", "contract-v1", "dot-aval")
	dst := filepath.Join(home, ".aval")
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func TestContractV1StoreIsStillReadable(t *testing.T) {
	home := fixtureHome(t)

	gs, err := generation.List(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 2 || gs[0].ID != fixtureNew || gs[1].ID != fixtureOld {
		t.Fatalf("List = %+v, want [%s %s] newest first", gs, fixtureNew, fixtureOld)
	}
	g := gs[1]
	wantBuilt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if !g.Built.Equal(wantBuilt) || g.Source != "abc123" || len(g.Adapters) != 1 || g.Adapters[0].Name != "fake" || g.Adapters[0].Files != 3 {
		t.Errorf("record = %+v", g)
	}
	for _, id := range []string{fixtureOld, fixtureNew} {
		if err := generation.Verify(home, id); err != nil {
			t.Errorf("Verify(%s) = %v, want the stored tree to hash to its contentHash", id, err)
		}
	}
	if _, err := os.Stat(filepath.Join(generation.Dir(home, fixtureOld, "fake"), "rules")); err != nil {
		t.Errorf("layout <id>/<adapter>/<kind>/ is gone: %v", err)
	}
}

func TestContractV1RecordKeysAreStable(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(generation.Root(fixtureHome(t)), fixtureOld, generation.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"id", "contentHash", "built", "source", "adapters"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("generation.json lost the key %q", k)
		}
	}
	// Re-encoding what the code reads must keep those keys.
	g, err := generation.Read(fixtureHome(t), fixtureOld)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(g)
	var again map[string]json.RawMessage
	if err := json.Unmarshal(out, &again); err != nil {
		t.Fatal(err)
	}
	for k := range raw {
		if _, ok := again[k]; !ok {
			t.Errorf("the record writes no %q any more", k)
		}
	}
}

func TestContractV1ActiveHistoryAndRollback(t *testing.T) {
	home := fixtureHome(t)
	if id, err := generation.Current(home); err != nil || id != fixtureNew {
		t.Fatalf("Current = %q, %v, want %s (the pointer is a file holding the id where there is no symlink)", id, err, fixtureNew)
	}
	if id, err := generation.Previous(home); err != nil || id != fixtureOld {
		t.Fatalf("Previous = %q, %v, want %s: rollback target", id, err, fixtureOld)
	}
	if err := generation.SetCurrent(home, fixtureOld); err != nil {
		t.Fatal(err)
	}
	if id, _ := generation.Current(home); id != fixtureOld {
		t.Errorf("after rollback Current = %q, want %s", id, fixtureOld)
	}
}

func TestContractV1PinsProtectFromPrune(t *testing.T) {
	home := fixtureHome(t)
	if !generation.Pinned(home, fixtureOld) || generation.Pinned(home, fixtureNew) {
		t.Fatal("pins/<id> marker files no longer say which generation is pinned")
	}
	if removed, err := generation.Prune(home); err != nil || len(removed) != 0 {
		t.Errorf("Prune = %v, %v, want nothing removed from a two-generation store", removed, err)
	}
	if err := generation.Pin(home, fixtureOld, false); err != nil {
		t.Fatal(err)
	}
	if generation.Pinned(home, fixtureOld) {
		t.Error("unpin left the marker")
	}
	if _, err := generation.Read(home, "gen-0000000000000000"); !errors.Is(err, generation.ErrUnknown) {
		t.Errorf("unknown id: %v, want ErrUnknown", err)
	}
}
