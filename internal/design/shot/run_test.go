package shot

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runFake(t *testing.T, env map[string]string) (*Report, string, error) {
	t.Helper()
	exe := fakeBrowserEnv(t, "serve")
	for k, v := range env {
		t.Setenv(k, v)
	}
	out := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rep, err := Run(ctx, Options{Browser: exe, URL: "http://127.0.0.1:1/x", Widths: []int{390, 768, 1440}, OutDir: out, Slug: "page"})
	return rep, out, err
}

func TestRun_WritesOnePNGPerWidth(t *testing.T) {
	rep, out, err := runFake(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"390", "768", "1440"} {
		b, err := os.ReadFile(filepath.Join(out, "page-"+w+".png"))
		if err != nil || !bytes.HasPrefix(b, []byte("\x89PNG")) {
			t.Fatalf("page-%s.png: %v (%d bytes)", w, err, len(b))
		}
	}
	if len(rep.Shots) != 3 || rep.Shots[1].Width != 768 || rep.Shots[1].Height != 1200 {
		t.Fatalf("report %+v", rep.Shots)
	}
	if p := rep.Problems(); len(p) != 0 {
		t.Fatalf("a clean page has problems: %v", p)
	}
}

func TestRun_ReportsOverflowAndClipping(t *testing.T) {
	rep, _, err := runFake(t, map[string]string{"AVAL_FAKE_SCROLL_EXTRA": "40", "AVAL_FAKE_CLIPPED": "p.long cut off"})
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(rep.Problems(), "\n")
	for _, want := range []string{"@390px  horizontal overflow: scrollWidth 430 > viewport 390 (+40px)", "[clipped] p.long cut off"} {
		if !strings.Contains(all, want) {
			t.Errorf("problems lack %q:\n%s", want, all)
		}
	}
}

func TestRun_OneSidewaysPixelIsTolerated(t *testing.T) {
	rep, _, err := runFake(t, map[string]string{"AVAL_FAKE_SCROLL_EXTRA": "1"})
	if err != nil || len(rep.Problems()) != 0 {
		t.Fatalf("err %v, problems %v", err, rep.Problems())
	}
}

func TestRun_NoBrowserProcessIsLeftBehind(t *testing.T) {
	_, _, err := runFake(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if aliveSupported && alive(fakePID(t)) {
		t.Fatal("the browser outlived the run")
	}
}
