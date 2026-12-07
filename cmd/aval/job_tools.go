package main

import (
	"os"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jobs"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/mcpserver"
)

// jobTools shows a jobs.Manager to the MCP server, which knows jobs only by
// the mcpserver.Jobs shape (adapters do not import each other).
type jobTools struct{ m jobs.Manager }

func (j jobTools) Run(argv []string) (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	meta, err := j.m.Run(argv, wd)
	return meta.ID, err
}

func (j jobTools) Status(id string) (mcpserver.JobStatus, error) {
	st, err := j.m.Status(id)
	return toolStatus(st), err
}

func (j jobTools) Tail(id, chain string) (string, error) { return j.m.Tail(id, chain) }
func (j jobTools) Kill(id string) error                  { return j.m.Kill(id) }

func (j jobTools) List() ([]mcpserver.JobStatus, error) {
	all, err := j.m.List()
	out := make([]mcpserver.JobStatus, 0, len(all))
	for _, st := range all {
		out = append(out, toolStatus(st))
	}
	return out, err
}

func toolStatus(st jobs.Status) mcpserver.JobStatus {
	return mcpserver.JobStatus{ID: st.ID, State: st.Name, Exit: st.Exit, Command: strings.Join(st.Argv, " ")}
}
