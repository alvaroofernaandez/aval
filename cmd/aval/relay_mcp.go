package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/mcpserver"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/workfacts"
	"github.com/alvaroofernaandez/aval/internal/relay/runtime"
)

// errRelayNoHandoff: resume --print found nothing to adopt.
var errRelayNoHandoff = errors.New("relay: no handoff waiting in this working tree")

// errRelayAdopted: another chat took the handoff first.
var errRelayAdopted = errors.New("relay: the handoff was already adopted by another chat")

// relayChain is the chain of the working tree at root: one per tree, as MCP
// over stdio carries no session id. AVAL_RELAY_CHAIN names it explicitly.
func relayChain(getenv func(string) string, root string) string {
	if c := getenv("AVAL_RELAY_CHAIN"); c != "" {
		return c
	}
	sum := sha256.Sum256([]byte(root))
	return hex.EncodeToString(sum[:8])
}

// relayMCP is `aval relay mcp`: the stdio MCP server every MCP-capable
// runtime can load. It is not `aval mcp`, which manages MCP servers (#42).
func relayMCP(c cmdIO) error {
	store, ok := relayStore(c.env)
	if !ok {
		return errors.New("relay: no state directory: set HOME or XDG_STATE_HOME")
	}
	root, err := relayRoot()
	if err != nil {
		return err
	}
	jm, err := jobManager(c.env)
	if err != nil {
		return err
	}
	started := time.Now()
	return mcpserver.Serve(context.Background(), c.stdin, c.stdout, mcpserver.Options{
		Handoffs: store, Chain: relayChain(c.env, root), Adopter: fmt.Sprintf("pid-%d", os.Getpid()),
		Policy: relayPolicy(c.env),
		Jobs:   jobTools{jm}, Ledger: jm.Ledger,
		Facts: func() relay.Capsule {
			wd, _ := os.Getwd()
			return relay.Capsule{Repo: facts.Repo(wd), Tree: workfacts.Tree(wd, started)}
		},
		Identify: identifyRuntime,
		Notify: func(text string) {
			if c.env("AVAL_RELAY_NOTIFY") != "0" {
				showNotification(c, text)
			}
		},
	})
}

// relayResumePrint is `aval relay resume --print`: adopt the handoff of this
// working tree and print it as a prompt to paste into a chat that cannot call
// the tools (a model that ignored the rules, or a client without MCP).
func relayResumePrint(c cmdIO) error {
	store, ok := relayStore(c.env)
	if !ok {
		return errors.New("relay: no state directory: set HOME or XDG_STATE_HOME")
	}
	root, err := relayRoot()
	if err != nil {
		return err
	}
	h, by, found, err := store.AdoptCheckpoint(relayChain(c.env, root), "print")
	switch {
	case err != nil:
		return err
	case !found:
		return errRelayNoHandoff
	case by != "":
		return fmt.Errorf("%w (%s)", errRelayAdopted, by)
	}
	_, err = fmt.Fprintln(c.stdout, mcpserver.ResumePrompt(h.Text))
	return err
}

// identifyRuntime maps an MCP client to its in-place relay profile (#68). The
// plugin generation is not known from the handshake, so the newest counts.
func identifyRuntime(client string) (mcpserver.Runtime, bool) {
	p, ok := runtime.Lookup(client, 0)
	return mcpserver.Runtime{Name: p.Name, Caps: p.Caps()}, ok
}
