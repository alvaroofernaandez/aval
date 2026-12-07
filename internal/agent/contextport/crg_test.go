package contextport

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// crgJSON is the shape `code-review-graph detect-changes` prints (checked
// against 2.2.2), cut to the fields the port reads.
const crgJSON = `{
  "summary": "Analyzed 1 changed file(s)",
  "risk_score": 0.3,
  "changed_functions": [{"name": "A", "file_path": "/r/a.go", "line_start": 2}],
  "test_gaps": [{"name": "A", "file": "/r/a.go", "line_start": 2}],
  "affected_flows": []
}`

// fakeCRG answers detect-changes with crgJSON for a base other than HEAD and
// with its plain-text answer for HEAD, like the real tool on a clean tree.
func fakeCRG() Runner {
	return func(ctx context.Context, dir, name string, a ...string) ([]byte, int, error) {
		if a[len(a)-1] == "HEAD" {
			return []byte("No changes detected.\n"), 0, nil
		}
		return []byte(crgJSON), 0, nil
	}
}

func TestCRGContractFake(t *testing.T) {
	RunGraphContract(t, func(t *testing.T) (CodeGraph, GraphFixture) {
		return CRG{Path: "crg-fake", Run: fakeCRG()}, GraphFixture{Repo: t.TempDir(), Base: "HEAD~1", Symbol: "A"}
	})
}

func TestGraphPassthroughContract(t *testing.T) {
	RunGraphContract(t, func(t *testing.T) (CodeGraph, GraphFixture) {
		return GraphPassthrough{}, GraphFixture{Repo: t.TempDir(), Base: "HEAD~1"}
	})
}

func TestCRGImpactReadsTheReport(t *testing.T) {
	got, err := CRG{Path: "crg-fake", Run: fakeCRG()}.Impact(context.Background(), t.TempDir(), "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Risk != 0.3 || got.Summary == "" || len(got.TestGaps) != 1 || got.Changed[0] != (Symbol{Name: "A", File: "/r/a.go", Line: 2}) {
		t.Fatalf("Impact = %+v", got)
	}
}

func TestCRGErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := (CRG{Run: fakeCRG()}).Impact(ctx, t.TempDir(), "HEAD~1"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("missing tool: error = %v, want ErrUnavailable", err)
	}
	failing := func(context.Context, string, string, ...string) ([]byte, int, error) { return nil, 1, nil }
	if _, err := (CRG{Path: "x", Run: failing}).Impact(ctx, t.TempDir(), "HEAD~1"); !errors.Is(err, ErrBackend) {
		t.Errorf("exit 1: error = %v, want ErrBackend", err)
	}
	garbage := func(context.Context, string, string, ...string) ([]byte, int, error) {
		return []byte("not json"), 0, nil
	}
	if _, err := (CRG{Path: "x", Run: garbage}).Impact(ctx, t.TempDir(), "HEAD~1"); !errors.Is(err, ErrBackend) {
		t.Errorf("unreadable output: error = %v, want ErrBackend", err)
	}
}

// The live half builds a graph of a throwaway repository with HOME in a temp
// dir, so the owner's graph registry is never touched. It skips when the tool
// or git is absent.
func TestCRGContractLive(t *testing.T) {
	crg, err1 := exec.LookPath("code-review-graph")
	_, err2 := exec.LookPath("git")
	if err1 != nil || err2 != nil || runtime.GOOS == "windows" {
		t.Skip("code-review-graph or git is not installed")
	}
	RunGraphContract(t, func(t *testing.T) (CodeGraph, GraphFixture) {
		home := t.TempDir()
		run := ExecRunner("HOME="+home, "XDG_DATA_HOME="+home, "XDG_CONFIG_HOME="+home)
		repo := t.TempDir()
		ctx := context.Background()
		sh := func(name string, args ...string) {
			t.Helper()
			if _, code, err := run(ctx, repo, name, args...); err != nil || code != 0 {
				t.Fatalf("%s %v: exit %d, %v", name, args, code, err)
			}
		}
		write := func(file, body string) {
			if err := os.WriteFile(filepath.Join(repo, file), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git := []string{"-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}
		sh("git", "init", "-q")
		write("a.go", "package a\n\nfunc A() int { return 1 }\n")
		write("b.go", "package a\n\nfunc B() int { return A() }\n")
		sh("git", append(git, "add", ".")...)
		sh("git", append(git, "commit", "-q", "-m", "one")...)
		write("a.go", "package a\n\nfunc A() int { return 2 }\n")
		sh("git", append(git, "commit", "-q", "-am", "two")...)
		sh(crg, "build", "--repo", repo)
		return CRG{Path: crg, Run: run}, GraphFixture{Repo: repo, Base: "HEAD~1", Symbol: "A"}
	})
}
