package contextport

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// fakeRTK stands in for the rtk binary: `rewrite` maps "ls ..." to "rtk ls
// ..." with the given code, and a command that starts with "rtk " prints a
// short summary. Everything else runs for real, so the raw runs are real.
func fakeRTK(code int) Runner {
	real := ExecRunner()
	return func(ctx context.Context, dir, name string, args ...string) ([]byte, int, error) {
		switch {
		case name == "rtk-fake" && len(args) == 2 && args[0] == "rewrite":
			if strings.HasPrefix(args[1], "ls") {
				return []byte("rtk " + args[1] + "\n"), code, nil
			}
			return nil, 1, nil
		case name == "rtk-fake":
			return []byte("rtk 0.0.0-fake\n"), 0, nil
		case name == "sh" && strings.Contains(args[1], "; rtk ls"):
			return []byte("5 files\n"), 0, nil
		}
		return real(ctx, dir, name, args...)
	}
}

func TestRTKContractFake(t *testing.T) {
	RunFilterContract(t, func(t *testing.T) (OutputFilter, Runner) {
		run := fakeRTK(0)
		return RTK{Path: "rtk-fake", Run: run}, run
	})
}

func TestRTKRewriteFollowsTheExitCode(t *testing.T) {
	for _, code := range []int{0, 3} {
		r := RTK{Path: "rtk-fake", Run: fakeRTK(code)}
		if got, c := r.Rewrite("ls -la"); c != code || got != "rtk ls -la\n" {
			t.Errorf("Rewrite = %q, %d; want the rewrite and %d", got, c, code)
		}
	}
	for _, code := range []int{1, 2} { // no equivalent, deny: the command is not rewritten
		r := RTK{Path: "rtk-fake", Run: fakeRTK(code)}
		out, err := r.Filter(context.Background(), t.TempDir(), "ls -la")
		if err != nil || bytes.Contains(out, []byte("5 files")) {
			t.Errorf("exit %d: Filter = %q, %v; want the raw listing", code, out, err)
		}
	}
}

func TestRTKMissingToolFiltersLikePassthrough(t *testing.T) {
	r := RTK{Run: ExecRunner()} // no Path: rtk is not installed
	if r.Available() {
		t.Fatal("an adapter without a path must not be available")
	}
	out, err := r.Filter(context.Background(), t.TempDir(), "printf hi")
	if err != nil || string(out) != "hi" {
		t.Fatalf("Filter = %q, %v; want the raw output and no error", out, err)
	}
}

func TestRTKVersion(t *testing.T) {
	if v := (RTK{Path: "rtk-fake", Run: fakeRTK(0)}).Version(); !strings.Contains(v, "0.0.0-fake") {
		t.Fatalf("Version = %q", v)
	}
}

func TestRTKUnstartableShellIsErrRun(t *testing.T) {
	_, err := RTK{Run: ExecRunner()}.Filter(context.Background(), t.TempDir()+"/missing", "true")
	if !errors.Is(err, ErrRun) {
		t.Fatalf("error = %v, want ErrRun", err)
	}
}

// The live half runs the real rtk with HOME in a temp dir, so its history
// database is never the owner's. It skips when rtk is absent.
func TestRTKContractLive(t *testing.T) {
	path, err := exec.LookPath("rtk")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("rtk is not installed (or no sh)")
	}
	RunFilterContract(t, func(t *testing.T) (OutputFilter, Runner) {
		run := ExecRunner("HOME="+t.TempDir(), "XDG_DATA_HOME="+t.TempDir(), "XDG_CONFIG_HOME="+t.TempDir())
		return RTK{Path: path, Run: run}, run
	})
}
