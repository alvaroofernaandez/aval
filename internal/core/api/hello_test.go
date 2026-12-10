//go:build unix

package api_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

func TestHelloReportsBuildMethodsAndEvents(t *testing.T) {
	c := dial(t, start(t, api.Options{Build: "0.6.0"}))
	var h api.Hello
	if err := c.Call("hello", api.Hello{Version: api.Version}, &h); err != nil {
		t.Fatal(err)
	}
	if h.Version != api.Version || h.Build != "0.6.0" {
		t.Errorf("hello = version %d build %q, want %d and 0.6.0", h.Version, h.Build, api.Version)
	}
	if !slices.IsSorted(h.Methods) {
		t.Errorf("methods are not sorted: %v", h.Methods)
	}
	for _, m := range []string{"hello", "ls", "model", "pane.split", "tab.new", "subscribe"} {
		if !slices.Contains(h.Methods, m) {
			t.Errorf("methods lack %q: %v", m, h.Methods)
		}
	}
	if len(h.Events) == 0 || !slices.Equal(h.Events, api.Events()) {
		t.Errorf("events = %v, want %v", h.Events, api.Events())
	}
}

func TestHelloBuildDefaultsToDev(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	var h api.Hello
	if err := c.Call("hello", api.Hello{Version: api.Version}, &h); err != nil {
		t.Fatal(err)
	}
	if h.Build != "dev" {
		t.Errorf("build = %q, want dev", h.Build)
	}
}

// Every Ev* constant of the package is in Events, so a new event cannot be
// served without being announced.
func TestEventsListsEveryEvConstant(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, f := range pkgs["api"].Files {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, s := range g.Specs {
				vs := s.(*ast.ValueSpec)
				for i, n := range vs.Names {
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if strings.HasPrefix(n.Name, "Ev") && ok && lit.Kind == token.STRING {
						want = append(want, strings.Trim(lit.Value, `"`))
					}
				}
			}
		}
	}
	got := slices.Clone(api.Events())
	slices.Sort(got)
	slices.Sort(want)
	if len(want) < 8 || !slices.Equal(got, want) {
		t.Errorf("Events() = %v, Ev* constants = %v", got, want)
	}
}

// An old client sends only the version, a newer one may send more; both connect.
func TestHelloAcceptsOtherRequestFields(t *testing.T) {
	sock := start(t, api.Options{})
	for _, params := range []string{`{"version":1}`, `{"version":1,"client":"desktop","build":"x"}`} {
		resp := raw(t, sock, `{"id":1,"method":"hello","params":`+params+`}`)
		if resp.Error != nil {
			t.Errorf("hello %s: %v", params, resp.Error)
		}
	}
}
