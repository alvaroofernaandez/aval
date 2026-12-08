package repoprofile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Command is one runnable step of a stack: its role (test, lint, ...) and the
// command line that does it.
type Command struct{ Name, Run string }

// Stack is one language the folder uses, with the commands that work in it.
type Stack struct {
	Name       string
	Manager    string
	Frameworks string
	Commands   []Command
}

// Detect returns one Stack per language marker found in dir, in the order
// Node, Go, Python.
func Detect(dir string) []Stack {
	exists := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
	var stacks []Stack
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		pkg := readPackage(b)
		s := Stack{Name: "Node", Manager: nodeManager(exists), Frameworks: frameworks(pkg.Deps, pkg.DevDeps)}
		for _, name := range []string{"test", "lint", "typecheck", "dev"} {
			if _, ok := pkg.Scripts[name]; ok {
				s.Commands = append(s.Commands, Command{name, s.Manager + " " + run(s.Manager, name)})
			}
		}
		stacks = append(stacks, s)
	}
	if exists("go.mod") {
		stacks = append(stacks, Stack{Name: "Go", Commands: []Command{{"test", "go test ./..."}, {"vet", "go vet ./..."}}})
	}
	if exists("pyproject.toml") || exists("requirements.txt") {
		stacks = append(stacks, pythonStack(dir, exists))
	}
	return stacks
}

type nodePackage struct {
	Scripts map[string]string `json:"scripts"`
	Deps    map[string]string `json:"dependencies"`
	DevDeps map[string]string `json:"devDependencies"`
}

func readPackage(b []byte) nodePackage {
	var pkg nodePackage
	_ = json.Unmarshal(b, &pkg)
	return pkg
}

// nodeManager picks the package manager from the lockfile; npm is the default.
func nodeManager(exists func(string) bool) string {
	switch {
	case exists("pnpm-lock.yaml"):
		return "pnpm"
	case exists("bun.lock"), exists("bun.lockb"):
		return "bun"
	case exists("yarn.lock"):
		return "yarn"
	}
	return "npm"
}

// pythonStack runs pytest, and ruff and mypy when pyproject.toml configures
// them; uv projects run everything through `uv run`.
func pythonStack(dir string, exists func(string) bool) Stack {
	s := Stack{Name: "Python"}
	prefix := ""
	if exists("uv.lock") {
		s.Manager, prefix = "uv", "uv run "
	}
	s.Commands = []Command{{"test", prefix + "pytest"}}
	toml, _ := os.ReadFile(filepath.Join(dir, "pyproject.toml"))
	if strings.Contains(string(toml), "[tool.ruff") {
		s.Commands = append(s.Commands, Command{"lint", prefix + "ruff check ."})
	}
	if strings.Contains(string(toml), "[tool.mypy") {
		s.Commands = append(s.Commands, Command{"typecheck", prefix + "mypy ."})
	}
	return s
}
