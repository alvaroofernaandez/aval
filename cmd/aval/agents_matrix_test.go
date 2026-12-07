package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
	"github.com/alvaroofernaandez/aval/internal/core/txsync"
)

const matrixDocHeader = "<!-- Generated: go test ./cmd/aval -run AgentsMatrixDoc -update. Do not edit by hand. -->\n\n" +
	"# Agent support matrix\n\n" +
	"What each runtime adapter of the single model supports. `full` means the element is rendered as is; `partial` means it is rendered with losses, and every loss is reported as a warning when aval renders; `unsupported` means it is not rendered and each element is reported. `aval agents matrix` prints the same table.\n\n"

func TestAgentsMatrixDocIsCurrent(t *testing.T) {
	got := matrixDocHeader + agentcfg.Matrix(txsync.Adapters(txsync.Options{})).Markdown()
	p := filepath.Join("..", "..", "docs", "agents-matrix.md")
	if *updateGolden {
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("docs/agents-matrix.md is out of date; regenerate it: go test ./cmd/aval -run AgentsMatrixDoc -update")
	}
}

func runMatrix(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	err := dispatch(append([]string{"agents", "matrix"}, args...), cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: func(string) string { return "" }})
	return out.String(), err
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs; regenerate with go test ./cmd/aval -run AgentsMatrix -update\ngot:\n%s", name, got)
	}
}

func TestAgentsMatrixTable(t *testing.T) {
	out, err := runMatrix(t)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "agents-matrix.golden", out)
}

func TestAgentsMatrixJSON(t *testing.T) {
	out, err := runMatrix(t, "--json")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "agents-matrix.json.golden", out)
}

func TestAgentsMatrixTakesNoOtherSubcommand(t *testing.T) {
	var ue *usageError
	if _, err := runMatrix(t, "extra"); !errors.As(err, &ue) {
		t.Errorf("err = %v, want a usage error", err)
	}
}

// Budget: the matrix reads declared support and renders nothing.
func TestAgentsMatrixIsFast(t *testing.T) {
	start := time.Now()
	if _, err := runMatrix(t); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Errorf("aval agents matrix took %v, budget 200ms", d)
	}
}
