// Package donegate is the Stop gate: before the agent says "done" it runs the
// project's typecheck and tests, scoped to what changed, and blocks once.
package donegate

import (
	"encoding/json"
	"errors"
	"path"
	"sort"
	"strings"
)

// ErrNotFound is what a Repo returns for a file that is not there.
var ErrNotFound = errors.New("donegate: file not found")

// Repo is the part of the working tree the detection looks at.
type Repo interface {
	Exists(rel string) bool
	Read(rel string) ([]byte, error)
}

// Command is one check to run.
type Command struct {
	Name string // vet, test or typecheck
	Argv []string
}

var codeExt = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true,
	".py": true, ".vue": true, ".svelte": true,
}

// IsCode reports whether a changed path is source code the gate checks.
// Documentation, JSON and other configuration never trigger it.
func IsCode(p string) bool { return codeExt[strings.ToLower(path.Ext(p))] }

func withExt(changed []string, exts ...string) []string {
	var out []string
	for _, p := range changed {
		for _, e := range exts {
			if strings.EqualFold(path.Ext(p), e) {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// Plan is the checks for the changed paths, scoped to them where the runner
// allows it. It is empty when the repo has nothing to run: no block then.
func Plan(changed []string, repo Repo) []Command {
	var out []Command
	out = append(out, goPlan(changed, repo)...)
	out = append(out, nodePlan(changed, repo)...)
	return append(out, pythonPlan(changed, repo)...)
}

func goPlan(changed []string, repo Repo) []Command {
	if !repo.Exists("go.mod") {
		return nil
	}
	seen := map[string]bool{}
	var pkgs []string
	for _, f := range withExt(changed, ".go") {
		dir := path.Dir(f)
		if dir != "." && !repo.Exists(dir) {
			continue // the package was deleted
		}
		pkg := "."
		if dir != "." {
			pkg = "./" + dir
		}
		if !seen[pkg] {
			seen[pkg] = true
			pkgs = append(pkgs, pkg)
		}
	}
	if len(pkgs) == 0 {
		return nil
	}
	sort.Strings(pkgs)
	return []Command{
		{"vet", append([]string{"go", "vet"}, pkgs...)},
		{"test", append([]string{"go", "test"}, pkgs...)},
	}
}

// toolPrefix is the way to run a locally installed tool with the repo's package manager.
func toolPrefix(repo Repo) []string {
	switch {
	case repo.Exists("pnpm-lock.yaml"):
		return []string{"pnpm", "exec"}
	case repo.Exists("bun.lock"), repo.Exists("bun.lockb"):
		return []string{"bunx"}
	case repo.Exists("yarn.lock"):
		return []string{"yarn"}
	}
	return []string{"npx", "--no-install"}
}

func nodePlan(changed []string, repo Repo) []Command {
	files := withExt(changed, ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte")
	raw, err := repo.Read("package.json")
	if len(files) == 0 || err != nil {
		return nil
	}
	var pkg struct {
		Deps    map[string]string `json:"dependencies"`
		DevDeps map[string]string `json:"devDependencies"`
	}
	_ = json.Unmarshal(raw, &pkg)
	has := func(n string) bool { _, a := pkg.Deps[n]; _, b := pkg.DevDeps[n]; return a || b }
	run := func(name string, args ...string) Command {
		return Command{name, append(append([]string{}, toolPrefix(repo)...), args...)}
	}
	var out []Command
	if repo.Exists("tsconfig.json") {
		out = append(out, run("typecheck", "tsc", "--noEmit"))
	}
	switch {
	case has("vitest"):
		out = append(out, run("test", append([]string{"vitest", "related", "--run"}, files...)...))
	case has("jest"):
		out = append(out, run("test", append(append([]string{"jest", "--findRelatedTests"}, files...), "--passWithNoTests")...))
	}
	return out
}

func pythonPlan(changed []string, repo Repo) []Command {
	if !repo.Exists("pyproject.toml") && !repo.Exists("requirements.txt") {
		return nil
	}
	var tests []string
	for _, f := range withExt(changed, ".py") {
		base := path.Base(f)
		if strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") {
			tests = append(tests, f)
		}
	}
	if len(tests) == 0 {
		return nil
	}
	argv := []string{"pytest", "-q"}
	if repo.Exists("uv.lock") {
		argv = append([]string{"uv", "run"}, argv...)
	}
	return []Command{{"test", append(argv, tests...)}}
}
