package secrets

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestDokployTargetKeepsSchemeHostPathOnlyPerRoot(t *testing.T) {
	file := filepath.Join(t.TempDir(), "private", "dokploy.targets")
	if _, err := LoadDokployTarget(file, "/r/a"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no file: err = %v, want fs.ErrNotExist", err)
	}
	if err := SaveDokployTarget(file, "/r/a", DokployTarget{URL: "https://u:p@d.test/base?t=1#f", App: "a1"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveDokployTarget(file, "/r/b", DokployTarget{URL: "https://e.test", App: "b1"}); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadDokployTarget(file, "/r/a"); err != nil || got != (DokployTarget{URL: "https://d.test/base", App: "a1"}) {
		t.Errorf("/r/a = %+v (%v), want scheme://host/path only", got, err)
	}
	if got, _ := LoadDokployTarget(file, "/r/b"); got.App != "b1" {
		t.Errorf("/r/b = %+v, want the other root kept", got)
	}
	if err := SaveDokployTarget(file, "/r/c", DokployTarget{URL: "::bad", App: "c"}); !errors.Is(err, ErrBadTargetURL) {
		t.Errorf("bad URL: err = %v, want ErrBadTargetURL", err)
	}
}
