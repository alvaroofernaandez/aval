package contextport

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

const rtkTimeout = 5 * time.Second

// RTK is the adapter over the rtk binary at Path; an empty Path is a missing
// tool and every method degrades to the raw behaviour.
type RTK struct {
	Path string
	Run  Runner
}

// Select returns the RTK adapter when rtk is on PATH and Passthrough when it
// is not. It stats PATH only, so the hook can call it on its hot path.
func Select(run Runner) OutputFilter {
	if p, err := exec.LookPath("rtk"); err == nil {
		return RTK{Path: p, Run: run}
	}
	return Passthrough{Run: run}
}

func (RTK) Name() string      { return "rtk" }
func (r RTK) Available() bool { return r.Path != "" }

func (r RTK) Version() string {
	ctx, cancel := context.WithTimeout(context.Background(), rtkTimeout)
	defer cancel()
	out, _, _ := r.Run(ctx, "", r.Path, "--version")
	return string(out)
}

func (r RTK) Rewrite(command string) (string, int) {
	ctx, cancel := context.WithTimeout(context.Background(), rtkTimeout)
	defer cancel()
	out, code, err := r.Run(ctx, "", r.Path, "rewrite", command)
	if err != nil {
		return "", -1
	}
	return string(out), code
}

func (r RTK) Filter(ctx context.Context, dir, command string) ([]byte, error) {
	if r.Available() {
		if rewritten, code := r.Rewrite(command); (code == 0 || code == 3) && strings.TrimSpace(rewritten) != "" {
			command = strings.TrimRight(rewritten, "\n")
		}
	}
	return shell(ctx, r.Run, dir, command)
}
