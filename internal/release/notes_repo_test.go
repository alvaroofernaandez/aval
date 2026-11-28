package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The release workflow builds the GitHub body from docs/releases/, and a Mermaid
// diagram without its table would stop the release at preflight. From v0.3.0 on,
// every notes pair must build, so the gap is found in the PR that adds it.
func TestRepoReleaseNotesBuildABody(t *testing.T) {
	root := filepath.Join("..", "..")
	files, err := filepath.Glob(filepath.Join(root, "docs", "releases", "v*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no release notes found: %v", err)
	}
	for _, f := range files {
		name := filepath.Base(f)
		if strings.HasSuffix(name, ".es.md") {
			continue
		}
		tag := strings.TrimSuffix(name, ".md")
		if v, err := Parse(tag); err != nil || v.Compare(Version{Minor: 3}) < 0 {
			continue
		}
		enPath, esPath, err := NotesFiles(tag)
		if err != nil {
			t.Fatal(err)
		}
		en, err := os.ReadFile(filepath.Join(root, enPath))
		if err != nil {
			t.Fatal(err)
		}
		es, err := os.ReadFile(filepath.Join(root, esPath))
		if err != nil {
			t.Errorf("%s: %v", tag, err)
			continue
		}
		if _, err := Body(BodyInput{Tag: tag, Repo: "o/r", EN: string(en), ES: string(es)}); err != nil {
			t.Errorf("%s: %v", tag, err)
		}
	}
}
