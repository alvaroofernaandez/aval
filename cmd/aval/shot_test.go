package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/design/shot"
)

// shotRun runs `aval shot` in process against fake deps.
func shotRun(t *testing.T, d *shotDeps, args ...string) (string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	env := envMap(withHomeVars(map[string]string{"HOME": t.TempDir(), "AVAL_LANG": "en", "AVAL_NO_UPDATE_CHECK": "1"}))
	err := runShot(args, cmdIO{stdout: &out, stderr: &errb, env: env, shot: d})
	return out.String() + errb.String(), err
}

var errBoom = errors.New("boom")

func cleanDeps(rep *shot.Report, seen *shot.Options) *shotDeps {
	return &shotDeps{
		detect: func() (string, error) { return "/fake/browser", nil },
		run: func(_ context.Context, o shot.Options) (*shot.Report, error) {
			if seen != nil {
				*seen = o
			}
			return rep, nil
		},
	}
}

func TestShot_PassesOnACleanReport(t *testing.T) {
	page := filepath.Join(t.TempDir(), "My Page.html")
	if err := os.WriteFile(page, []byte("<p>x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var seen shot.Options
	rep := &shot.Report{URL: "u", Shots: []shot.Shot{{Width: 390, Path: "a-390.png", ScrollWidth: 390, Height: 800}}}
	out, err := shotRun(t, cleanDeps(rep, &seen), page, "--widths=390,1024", "--out="+t.TempDir())
	if err != nil {
		t.Fatalf("err %v\n%s", err, out)
	}
	if seen.Slug != "my-page" || len(seen.Widths) != 2 || seen.Widths[1] != 1024 || !strings.HasPrefix(seen.URL, "file://") || seen.Browser != "/fake/browser" {
		t.Errorf("options %+v", seen)
	}
	if !strings.Contains(out, "shot: OK") {
		t.Errorf("output %q", out)
	}
}

func TestShot_FindingsExitNonZero(t *testing.T) {
	rep := &shot.Report{Shots: []shot.Shot{{Width: 390, ScrollWidth: 500, Clipped: []string{"p cut"}}}}
	out, err := shotRun(t, cleanDeps(rep, nil), "http://localhost:3000/a/b", "--out="+t.TempDir())
	if !errors.Is(err, errChecksFailed) {
		t.Fatalf("err %v, want errChecksFailed", err)
	}
	if !strings.Contains(out, "shot: FAIL") || !strings.Contains(out, "horizontal overflow") || !strings.Contains(out, "[clipped] p cut") {
		t.Errorf("output %q", out)
	}
}

func TestShot_NoBrowserIsAnError(t *testing.T) {
	d := &shotDeps{detect: func() (string, error) { return "", shot.ErrNoBrowser }}
	if _, err := shotRun(t, d, "http://localhost:3000"); !errors.Is(err, shot.ErrNoBrowser) {
		t.Fatalf("err %v, want ErrNoBrowser", err)
	}
}

func TestShot_RenderFailureIsNotAPass(t *testing.T) {
	d := &shotDeps{detect: func() (string, error) { return "/b", nil },
		run: func(context.Context, shot.Options) (*shot.Report, error) { return nil, errBoom }}
	_, err := shotRun(t, d, "http://localhost:3000")
	if !errors.Is(err, errBoom) {
		t.Fatalf("err %v", err)
	}
}

func TestShot_BadInput(t *testing.T) {
	for _, args := range [][]string{{}, {"--widths=abc", "http://x.test"}, {"--widths=50", "http://x.test"}} {
		var ue *usageError
		if _, err := shotRun(t, cleanDeps(&shot.Report{}, nil), args...); !errors.As(err, &ue) {
			t.Errorf("%v: err %v, want a usage error", args, err)
		}
	}
	if _, err := shotRun(t, cleanDeps(&shot.Report{}, nil), "/nonexistent/page.html"); !errors.Is(err, errShotFile) {
		t.Errorf("missing file: %v", err)
	}
}
