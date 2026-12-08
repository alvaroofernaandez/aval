package repoprofile

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestDetectStacks(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  Stack
	}{
		{"go", map[string]string{"go.mod": "module x\n"},
			Stack{Name: "Go", Commands: []Command{{"test", "go test ./..."}, {"vet", "go vet ./..."}}}},
		{"node pnpm", map[string]string{
			"package.json":   `{"scripts":{"test":"vitest","lint":"eslint .","typecheck":"tsc --noEmit","build":"x"},"dependencies":{"next":"1"}}`,
			"pnpm-lock.yaml": ""},
			Stack{Name: "Node", Manager: "pnpm", Frameworks: "next",
				Commands: []Command{{"test", "pnpm test"}, {"lint", "pnpm lint"}, {"typecheck", "pnpm typecheck"}}}},
		{"node npm", map[string]string{"package.json": `{"scripts":{"test":"jest","dev":"x"}}`},
			Stack{Name: "Node", Manager: "npm", Commands: []Command{{"test", "npm test"}, {"dev", "npm run dev"}}}},
		{"python uv", map[string]string{"pyproject.toml": "[tool.ruff]\n[tool.mypy]\n", "uv.lock": ""},
			Stack{Name: "Python", Manager: "uv", Commands: []Command{{"test", "uv run pytest"}, {"lint", "uv run ruff check ."}, {"typecheck", "uv run mypy ."}}}},
		{"python plain", map[string]string{"requirements.txt": "pytest\n"},
			Stack{Name: "Python", Commands: []Command{{"test", "pytest"}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for f, body := range c.files {
				w(t, filepath.Join(dir, f), body)
			}
			got := Detect(dir)
			if len(got) != 1 || !reflect.DeepEqual(got[0], c.want) {
				t.Fatalf("Detect = %+v, want [%+v]", got, c.want)
			}
		})
	}
	if got := Detect(t.TempDir()); len(got) != 0 {
		t.Errorf("empty dir detected %+v", got)
	}
}
