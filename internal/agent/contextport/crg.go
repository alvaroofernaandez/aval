package contextport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
)

// CRG is the adapter over code-review-graph at Path: `detect-changes` prints
// the impact of a diff as JSON. The adapter never builds or updates the graph.
type CRG struct {
	Path string
	Run  Runner
}

// SelectGraph returns the CRG adapter when code-review-graph is on PATH and
// GraphPassthrough when it is not.
func SelectGraph(run Runner) CodeGraph {
	if p, err := exec.LookPath("code-review-graph"); err == nil {
		return CRG{Path: p, Run: run}
	}
	return GraphPassthrough{}
}

func (CRG) Name() string      { return "code-review-graph" }
func (c CRG) Available() bool { return c.Path != "" }

func (c CRG) Impact(ctx context.Context, repo, base string) (Impact, error) {
	if !c.Available() {
		return Impact{}, ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return Impact{}, err
	}
	out, code, err := c.Run(ctx, repo, c.Path, "detect-changes", "--repo", repo, "--base", base)
	if err != nil {
		return Impact{}, fmt.Errorf("%w: %v", ErrBackend, err)
	}
	if code != 0 {
		return Impact{}, fmt.Errorf("%w: exit %d", ErrBackend, code)
	}
	if bytes.HasPrefix(bytes.TrimSpace(out), []byte("No changes")) {
		return Impact{}, nil // the tool's plain-text answer for a clean diff
	}
	var rep struct {
		Summary string  `json:"summary"`
		Risk    float64 `json:"risk_score"`
		Changed []struct {
			Name string `json:"name"`
			File string `json:"file_path"`
			Line int    `json:"line_start"`
		} `json:"changed_functions"`
		Gaps []struct {
			Name string `json:"name"`
			File string `json:"file"`
			Line int    `json:"line_start"`
		} `json:"test_gaps"`
	}
	if err := json.Unmarshal(out, &rep); err != nil {
		return Impact{}, fmt.Errorf("%w: %v", ErrBackend, err)
	}
	imp := Impact{Summary: rep.Summary, Risk: rep.Risk}
	for _, s := range rep.Changed {
		imp.Changed = append(imp.Changed, Symbol{Name: s.Name, File: s.File, Line: s.Line})
	}
	for _, s := range rep.Gaps {
		imp.TestGaps = append(imp.TestGaps, Symbol{Name: s.Name, File: s.File, Line: s.Line})
	}
	return imp, nil
}
