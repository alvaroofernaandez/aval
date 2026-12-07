package main

import (
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/repoloc"
)

func testDocFlags() *flag.FlagSet {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Bool("zeta", false, "last flag")
	fs.String("alpha", "x", "first flag")
	return fs
}

func TestCLIDocs_RendersGroupsAndFlags(t *testing.T) {
	got := renderCLIDocs(
		[]string{"Setup", "Health"},
		[]docCommand{
			{command{"ping", "[--loud]", "Health"}, "Checks the line", nil},
			{command{"build", "<target>", "Setup"}, "Builds a target", testDocFlags()},
		},
		testDocFlags(),
	)
	want := "## Setup\n\n### aval build\n\n```text\n" + commandHelp(docCommand{command{"build", "<target>", "Setup"}, "Builds a target", testDocFlags()}) + "```\n"
	if !strings.Contains(got, want) {
		t.Fatalf("section missing in:\n%s", got)
	}
	if strings.Index(got, "## Setup") > strings.Index(got, "## Health") {
		t.Fatalf("groups out of order:\n%s", got)
	}
	if !strings.Contains(got, "  --alpha string  first flag (default x)\n  --zeta          last flag\n") {
		t.Fatalf("flags not sorted or formatted:\n%s", got)
	}
	if !strings.Contains(got, "## Global flags") || strings.Contains(got, "\r") {
		t.Fatalf("global flags missing or CR in output:\n%s", got)
	}
}

func TestCLIDocsInSync(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "cli.md"))
	if err != nil {
		t.Fatalf("docs/cli.md: %v; run `aval dev docs --write`", err)
	}
	if got := cliDocs(); string(raw) != got {
		t.Fatalf("docs/cli.md is out of date with the command table; run `aval dev docs --write`")
	}
}

// dispatchedCommands are the command names the dispatch compares with or
// switches on, read from the Go syntax of main.go and core_dispatch.go.
func dispatchedCommands(t *testing.T) map[string]bool {
	t.Helper()
	found := map[string]bool{}
	fset := token.NewFileSet()
	for _, file := range []string{"main.go", "core_dispatch.go"} {
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		isName := func(e ast.Expr) bool {
			switch x := e.(type) {
			case *ast.Ident:
				return x.Name == "name"
			case *ast.CallExpr:
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Arg" || len(x.Args) != 1 {
					return false
				}
				zero, isLit := x.Args[0].(*ast.BasicLit)
				return isLit && zero.Value == "0"
			}
			return false
		}
		lit := func(e ast.Expr) (string, bool) {
			b, ok := e.(*ast.BasicLit)
			if !ok || b.Kind != token.STRING {
				return "", false
			}
			s, err := strconv.Unquote(b.Value)
			return s, err == nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BinaryExpr:
				if x.Op == token.EQL && isName(x.X) {
					if s, ok := lit(x.Y); ok {
						found[s] = true
					}
				}
			case *ast.SwitchStmt:
				if x.Tag != nil && isName(x.Tag) {
					for _, st := range x.Body.List {
						for _, e := range st.(*ast.CaseClause).List {
							if s, ok := lit(e); ok {
								found[s] = true
							}
						}
					}
				}
			}
			return true
		})
	}
	return found
}

func TestCLIDocs_EveryDispatchedCommandIsInTheTable(t *testing.T) {
	dispatched := dispatchedCommands(t)
	if len(dispatched) < 20 {
		t.Fatalf("read only %d dispatched commands: the syntax reader is stale", len(dispatched))
	}
	table := map[string]bool{}
	for _, c := range commands {
		table[c.name] = true
		if !dispatched[c.name] {
			t.Errorf("command %q is in the table but nothing dispatches it", c.name)
		}
	}
	for name := range dispatched {
		if !table[name] {
			t.Errorf("command %q is dispatched but has no entry in the command table", name)
		}
	}
}

func TestCLIDocs_HelpMatchesTheDocument(t *testing.T) {
	doc := cliDocs()
	for _, d := range docCommands() {
		r := runIn(t, map[string]string{"AVAL_NO_UPDATE_CHECK": "1"}, "", d.name, "--help")
		if r.code != 0 || r.stdout != commandHelp(d) {
			t.Errorf("aval %s --help: exit %d, stdout %q, want exit 0 and the section of docs/cli.md", d.name, r.code, r.stdout)
		}
		if !strings.Contains(doc, commandHelp(d)) {
			t.Errorf("section of %s is not in the document", d.name)
		}
	}
}

func TestDevDocs_PrintsOrWritesTheDocument(t *testing.T) {
	r := runIn(t, map[string]string{"AVAL_NO_UPDATE_CHECK": "1"}, "", "dev", "docs")
	if r.code != 0 || r.stdout != cliDocs() {
		t.Fatalf("exit %d, stdout is not the document", r.code)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "cli.md")
	r = runIn(t, map[string]string{"AVAL_NO_UPDATE_CHECK": "1"}, "", "dev", "docs", "--write", "--out", target)
	if raw, err := os.ReadFile(target); r.code != 0 || err != nil || string(raw) != cliDocs() {
		t.Fatalf("exit %d, err %v: --write did not write the document", r.code, err)
	}
}

// A worktree or another clone is the repo the command targets; the path
// install recorded is only the fallback outside any checkout.
func TestDevDocs_WriteTargetsTheCheckoutOfTheWorkingDirectory(t *testing.T) {
	newRepo := func() string {
		d := t.TempDir()
		if err := os.MkdirAll(filepath.Join(d, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "install.manifest"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return d
	}
	installed, local := newRepo(), newRepo()
	home := t.TempDir()
	env := withHomeVars(map[string]string{"HOME": home, "AVAL_NO_UPDATE_CHECK": "1"})
	if err := repoloc.Save(repoloc.ConfigPath(func(k string) string { return env[k] }, home, runtime.GOOS), installed); err != nil {
		t.Fatal(err)
	}
	runFrom := func(dir string) invocation {
		t.Chdir(dir)
		return runIn(t, env, "", "dev", "docs", "--write")
	}

	if r := runFrom(filepath.Join(local, "docs")); r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(local, "docs", "cli.md")); err != nil {
		t.Errorf("not written in the working directory's repo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(installed, "docs", "cli.md")); err == nil {
		t.Errorf("written in the recorded install path")
	}

	if r := runFrom(t.TempDir()); r.code != 0 {
		t.Fatalf("outside any repo: exit %d, stderr %q", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(installed, "docs", "cli.md")); err != nil {
		t.Errorf("outside any repo the recorded path is the fallback: %v", err)
	}
}

func BenchmarkCLIDocs(b *testing.B) {
	for b.Loop() {
		cliDocs()
	}
}
