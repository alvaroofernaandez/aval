package pdfreport

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitScaffolds(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "propuestas", "acme")
	var ranIn, ran []string
	var assets AssetOptions
	var out bytes.Buffer
	err := Init(InitOptions{
		Dir: dir, Out: &out,
		Assets:      AssetOptions{BrandDir: "brand", People: []string{"ana"}},
		BuildAssets: func(o AssetOptions) error { assets = o; return nil },
		Run: func(cwd string, name string, args ...string) error {
			ranIn = append(ranIn, cwd)
			ran = append(ran, name+" "+strings.Join(args, " "))
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The templates ship inside the binary; each file carries a marker of its real content.
	for p, want := range map[string]string{
		"informe.html":      `href="assets/brand.css"`,
		"render.mjs":        "brand.css",
		".agents/DESIGN.md": "# ",
	} {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil || !strings.Contains(string(b), want) {
			t.Errorf("%s lacks %q: %v", p, want, err)
		}
	}
	if assets.Project != dir || assets.BrandDir != "brand" || len(assets.People) != 1 {
		t.Errorf("assets options %+v", assets)
	}
	if got := strings.Join(ran, "|"); got != "npm init -y|npm i playwright" {
		t.Errorf("npm calls: %s", got)
	}
	for _, c := range ranIn {
		if c != dir {
			t.Errorf("npm ran in %s, want %s", c, dir)
		}
	}
	for _, want := range []string{"Ready in " + dir, "node render.mjs", "Every guard must read 'none'"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}
