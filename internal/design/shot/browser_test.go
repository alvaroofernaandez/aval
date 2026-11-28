//go:build browser

package shot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func realBrowser(t *testing.T) string {
	t.Helper()
	p, err := Detect(runtime.GOOS, os.Getenv, func(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() })
	if err != nil {
		t.Skip("no browser installed:", err)
	}
	return p
}

const page = `<!doctype html><meta name=viewport content="width=device-width"><body style="margin:0">%s</body>`

var pages = map[string]string{
	"clean":    `<p>Short and fitting.</p><button>One</button> <button>Two</button>`,
	"overflow": `<div style="width:2000px;height:20px;background:#ccc">wide</div>`,
	"clipped":  `<div style="width:60px;overflow:hidden;white-space:nowrap">this text is far longer than its box</div>`,
	"overlap":  `<button style="position:absolute;left:10px;top:10px;width:120px;height:40px">A</button><button style="position:absolute;left:60px;top:20px;width:120px;height:40px">B</button>`,
}

func TestBrowser_Pages(t *testing.T) {
	exe := realBrowser(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[strings.Trim(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(strings.Replace(page, "%s", body, 1)))
	}))
	defer srv.Close()
	cases := []struct{ name, want string }{
		{"clean", ""},
		// The numbers are what shot.mjs printed on the same pages (parity, issue #43).
		{"overflow", "scrollWidth 2000 > viewport 390 (+1610px)"}, {"clipped", "151px of text cut off horizontally, no ellipsis"}, {"overlap", `button "A" overlaps button "B" by 44%`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := t.TempDir()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			start := time.Now()
			rep, err := Run(ctx, Options{Browser: exe, URL: srv.URL + "/" + c.name, Widths: []int{390, 768, 1440}, OutDir: out, Slug: c.name})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range []string{"390", "768", "1440"} {
				if st, err := os.Stat(filepath.Join(out, c.name+"-"+w+".png")); err != nil || st.Size() < 100 {
					t.Fatalf("%s png: %v", w, err)
				}
			}
			all := strings.Join(rep.Problems(), "\n")
			if (c.want == "") != (all == "") || !strings.Contains(all, c.want) {
				t.Fatalf("want %q in problems, got:\n%s", c.want, all)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("capture took %s, budget is 5s", d)
			}
		})
	}
}
