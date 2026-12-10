package tests

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// undocumented is the names that have no table row (a line that starts with
// "| `name` |") in doc.
func undocumented(doc string, names []string) []string {
	var missing []string
	for _, n := range names {
		if !strings.Contains(doc, "\n| `"+n+"` |") {
			missing = append(missing, n)
		}
	}
	return missing
}

// servedNames reads, from the source of internal/core/api (tests/ may not
// import it), the keys of the methods map plus hello, and the string value of
// every Ev* constant: what hello reports.
func servedNames(t *testing.T, apiDir string) (methods, events []string) {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, apiDir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	methods = []string{"hello"}
	for _, f := range pkgs["api"].Files {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, s := range g.Specs {
				vs, ok := s.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, n := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					switch {
					case g.Tok == token.CONST && strings.HasPrefix(n.Name, "Ev"):
						if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							v, _ := strconv.Unquote(lit.Value)
							events = append(events, v)
						}
					case g.Tok == token.VAR && n.Name == "methods":
						if cl, ok := vs.Values[i].(*ast.CompositeLit); ok {
							for _, el := range cl.Elts {
								if kv, ok := el.(*ast.KeyValueExpr); ok {
									if lit, ok := kv.Key.(*ast.BasicLit); ok {
										v, _ := strconv.Unquote(lit.Value)
										methods = append(methods, v)
									}
								}
							}
						}
					}
				}
			}
		}
	}
	return methods, events
}

// Every method and event the core serves has a row in docs/core-protocol.md,
// so the page and the served lists cannot drift.
func TestDocsCoreProtocolListsEveryMethodAndEvent(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "docs", "core-protocol.md"))
	if err != nil {
		t.Fatal(err)
	}
	methods, events := servedNames(t, filepath.Join(root, "internal", "core", "api"))
	if len(methods) < 20 || len(events) < 8 {
		t.Fatalf("found %d methods and %d events in the source, too few to be the served lists", len(methods), len(events))
	}
	doc := string(b)
	if m := undocumented(doc, methods); len(m) > 0 {
		t.Errorf("methods served but missing from docs/core-protocol.md: %v", m)
	}
	if e := undocumented(doc, events); len(e) > 0 {
		t.Errorf("events served but missing from docs/core-protocol.md: %v", e)
	}
}

func TestUndocumentedFindsAMissingRow(t *testing.T) {
	doc := "x\n| `ls` | none | [] |\n| `run` | {} | {} |\n"
	if got := undocumented(doc, []string{"ls", "run", "kill"}); len(got) != 1 || got[0] != "kill" {
		t.Errorf("undocumented = %v, want [kill]", got)
	}
}
