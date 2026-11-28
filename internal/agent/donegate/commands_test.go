package donegate

import (
	"reflect"
	"testing"
)

type fakeRepo map[string]string

func (r fakeRepo) Exists(p string) bool { _, ok := r[p]; return ok }
func (r fakeRepo) Read(p string) ([]byte, error) {
	if s, ok := r[p]; ok {
		return []byte(s), nil
	}
	return nil, ErrNotFound
}

func TestIsCode(t *testing.T) {
	for p, want := range map[string]bool{
		"main.go": true, "internal/a/b_test.go": true, "src/App.tsx": true, "lib/x.js": true, "tool.py": true,
		"README.md": false, "docs/guide.md": false, "package.json": false, "tsconfig.json": false, "config/x.yaml": false,
		"go.mod": false, "odd/tasks/p.md": false, "logo.svg": false, "Makefile": false,
	} {
		if got := IsCode(p); got != want {
			t.Errorf("IsCode(%q) = %v, want %v", p, got, want)
		}
	}
}

func argvs(cs []Command) [][]string {
	var out [][]string
	for _, c := range cs {
		out = append(out, c.Argv)
	}
	return out
}

func TestPlanGoScopesToTheChangedPackages(t *testing.T) {
	repo := fakeRepo{"go.mod": "module x", "internal/a": "", "cmd/b": ""}
	got := argvs(Plan([]string{"internal/a/a.go", "internal/a/a_test.go", "cmd/b/main.go"}, repo))
	want := [][]string{{"go", "vet", "./cmd/b", "./internal/a"}, {"go", "test", "./cmd/b", "./internal/a"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPlanGoRootPackageAndDeletedDirectory(t *testing.T) {
	repo := fakeRepo{"go.mod": "module x"}
	got := argvs(Plan([]string{"main.go", "gone/old.go"}, repo))
	want := [][]string{{"go", "vet", "."}, {"go", "test", "."}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPlanNothingDetectedMeansNoCommands(t *testing.T) {
	if got := Plan([]string{"main.go"}, fakeRepo{}); len(got) != 0 {
		t.Fatalf("no go.mod: got %v", got)
	}
	if got := Plan([]string{"a.ts"}, fakeRepo{"package.json": `{}`}); len(got) != 0 {
		t.Fatalf("no tsconfig and no runner: got %v", got)
	}
}

func TestPlanTypeScriptTypechecksAndRunsRelatedTests(t *testing.T) {
	repo := fakeRepo{"package.json": `{"devDependencies":{"vitest":"1"}}`, "tsconfig.json": "{}", "pnpm-lock.yaml": ""}
	got := argvs(Plan([]string{"src/a.ts", "src/b.tsx"}, repo))
	want := [][]string{
		{"pnpm", "exec", "tsc", "--noEmit"},
		{"pnpm", "exec", "vitest", "related", "--run", "src/a.ts", "src/b.tsx"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPlanJestAndNpm(t *testing.T) {
	repo := fakeRepo{"package.json": `{"dependencies":{"jest":"1"}}`}
	got := argvs(Plan([]string{"a.js"}, repo))
	want := [][]string{{"npx", "--no-install", "jest", "--findRelatedTests", "a.js", "--passWithNoTests"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPlanPythonRunsOnlyTheChangedTests(t *testing.T) {
	repo := fakeRepo{"pyproject.toml": "", "uv.lock": ""}
	got := argvs(Plan([]string{"pkg/mod.py", "tests/test_mod.py", "tests/mod_test.py"}, repo))
	want := [][]string{{"uv", "run", "pytest", "-q", "tests/test_mod.py", "tests/mod_test.py"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := Plan([]string{"pkg/mod.py"}, repo); len(got) != 0 {
		t.Fatalf("no test file changed: got %v", got)
	}
}
