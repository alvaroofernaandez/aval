package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeRtkOnPath puts a shell script named rtk first on PATH: `rewrite` answers
// "rtk <command>" (exit 0), anything else exits 1.
func fakeRtkOnPath(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake rtk is a shell script")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = rewrite ] && { echo \"rtk $2\"; exit 0; }\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "rtk"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
}

// rtkOnPath puts a shell script named rtk first on PATH and returns the file
// that records its argv, one line per process started.
func rtkOnPath(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in rtk is a shell script")
	}
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "argv")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n" + body
	if err := os.WriteFile(filepath.Join(bin, "rtk"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
	return log
}

func runRewriteHook(t *testing.T) (out, errw string) {
	t.Helper()
	var o, e bytes.Buffer
	io := procIO(strings.NewReader(`{"tool_input":{"command":"git status"}}`), &o)
	io.stderr = &e
	if err := runHook([]string{"rtk-rewrite"}, io); err != nil {
		t.Fatal(err)
	}
	return o.String(), e.String()
}

// The hook asks rtk one question per call: `rtk rewrite`. A version probe is a
// second process on the hot path.
func TestRunHookRunsExactlyOneRtkProcess(t *testing.T) {
	log := rtkOnPath(t, "[ \"$1\" = rewrite ] && { echo \"rtk $2\"; exit 0; }\nexit 1\n")
	out, _ := runRewriteHook(t)
	if !strings.Contains(out, `"command": "rtk git status"`) {
		t.Fatalf("hook output = %q, want the rewrite", out)
	}
	argv, _ := os.ReadFile(log)
	if lines := strings.Split(strings.TrimSpace(string(argv)), "\n"); len(lines) != 1 || lines[0] != "rewrite git status" {
		t.Errorf("rtk was started as %q, want exactly one `rewrite git status`", lines)
	}
}

// An rtk too old to know `rewrite` (clap: usage on stderr, exit 2) or one that
// prints nothing is passthrough: no output, no warning, the command runs as written.
func TestRunHookOldRtkDegradesToPassthrough(t *testing.T) {
	for name, body := range map[string]string{
		"no rewrite subcommand": "echo \"error: unrecognized subcommand 'rewrite'\" >&2\nexit 2\n",
		"exit 0, no output":     "exit 0\n",
		"crashes":               "exit 101\n",
	} {
		t.Run(name, func(t *testing.T) {
			rtkOnPath(t, body)
			if out, errw := runRewriteHook(t); out != "" || errw != "" {
				t.Errorf("stdout %q, stderr %q; want silent passthrough", out, errw)
			}
		})
	}
}

func TestRunHookRtkRewriteUsesTheSelectedFilter(t *testing.T) {
	fakeRtkOnPath(t)
	var out bytes.Buffer
	if err := runHook([]string{"rtk-rewrite"}, procIO(strings.NewReader(`{"tool_input":{"command":"git status"}}`), &out)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"command": "rtk git status"`) {
		t.Errorf("hook output = %q, want the command rewritten by the rtk adapter", out.String())
	}
}

// The issue's budget: the rewrite hook, with the rtk adapter and with
// passthrough, answers inside 20 ms. The fastest of several runs is the cost of the
// hook itself; a loaded machine slows the others, not it.
func TestRunHookRtkRewriteStaysUnder20ms(t *testing.T) {
	fastest := func() time.Duration {
		var d []time.Duration
		for range 15 {
			start := time.Now()
			_ = runHook([]string{"rtk-rewrite"}, procIO(strings.NewReader(`{"tool_input":{"command":"git status"}}`), &bytes.Buffer{}))
			d = append(d, time.Since(start))
		}
		slices.Sort(d)
		return d[0]
	}
	t.Run("passthrough", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if m := fastest(); m > 20*time.Millisecond {
			t.Errorf("fastest %v, budget 20ms", m)
		}
	})
	t.Run("rtk adapter", func(t *testing.T) {
		fakeRtkOnPath(t)
		if m := fastest(); m > 20*time.Millisecond {
			t.Errorf("fastest %v, budget 20ms", m)
		}
	})
}
