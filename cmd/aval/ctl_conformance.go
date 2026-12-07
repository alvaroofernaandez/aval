package main

import (
	"fmt"
	"io"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// runCtlConformance is `aval ctl conformance --protocol N -- <client...>`: the
// protocol conformance suite of docs/core-protocol.md, for a client written in
// any language. It prints one line per case and exits 1 when a case fails.
func runCtlConformance(args []string, c cmdIO) error {
	fs := newFlagSet("conformance", io.Discard)
	protocol := fs.Int("protocol", 0, "the protocol version the client targets")
	if err := fs.Parse(args); err != nil || *protocol == 0 || fs.NArg() == 0 {
		return ctlUsageErr(c)
	}
	results, err := api.RunConformance(api.ConformanceOptions{Protocol: *protocol, Client: fs.Args()})
	if err != nil {
		return err
	}
	failed := 0
	for _, r := range results {
		if r.Err != nil {
			failed++
			fmt.Fprintf(c.stdout, "FAIL %s: %v\n", r.Name, r.Err)
			continue
		}
		fmt.Fprintf(c.stdout, "ok   %s\n", r.Name)
	}
	if failed > 0 {
		fmt.Fprintf(c.stdout, "%d of %d cases failed\n", failed, len(results))
		return exitCode(1)
	}
	return nil
}
