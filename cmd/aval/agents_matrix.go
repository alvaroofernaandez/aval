package main

import (
	"fmt"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
	"github.com/alvaroofernaandez/aval/internal/core/txsync"
)

const agentsUsage = "usage: aval agents matrix [--json]"

// runAgents is `aval agents`: today only the support matrix of the adapters.
func runAgents(args []string, _ uiFlags, c cmdIO) error {
	if len(args) == 0 || args[0] != "matrix" {
		return newUsage(agentsUsage)
	}
	fs := newFlagSet("agents matrix", c.stderr)
	asJSON := fs.Bool("json", false, "print the matrix as JSON")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
		return newUsage(agentsUsage)
	}
	m := agentcfg.Matrix(txsync.Adapters(txsync.Options{}))
	if *asJSON {
		b, err := m.JSON()
		if err != nil {
			return err
		}
		_, err = c.stdout.Write(b)
		return err
	}
	_, err := fmt.Fprint(c.stdout, m.Table())
	return err
}
