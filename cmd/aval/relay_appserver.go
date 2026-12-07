package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/appserver"
)

const relayAppServerUsage = "usage: aval relay appserver [--sock <path>] [--thread <id>] [--text <capsule>] [--compact]"

// appServerTimeout bounds the whole exchange with the app-server.
const appServerTimeout = 60 * time.Second

type appServerArgs struct {
	sock, thread, text string
	compact            bool
}

func parseAppServerArgs(args []string) (appServerArgs, error) {
	var a appServerArgs
	for i := 0; i < len(args); i++ {
		switch f := args[i]; {
		case f == "--compact":
			a.compact = true
		case (f == "--sock" || f == "--thread" || f == "--text") && i+1 < len(args):
			i++
			switch f {
			case "--sock":
				a.sock = args[i]
			case "--thread":
				a.thread = args[i]
			default:
				a.text = args[i]
			}
		default:
			return a, newUsage(relayAppServerUsage)
		}
	}
	return a, nil
}

// relayAppServer runs `aval relay appserver`: on a Codex app-server it injects a capsule into a thread and/or compacts it. --sock names the unix
// socket of `codex app-server --listen unix://PATH`.
func relayAppServer(args []string, c cmdIO) error {
	a, err := parseAppServerArgs(args)
	if err != nil {
		return err
	}
	if a.text == "" && !a.compact {
		return newUsage(relayAppServerUsage)
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	// Without a socket the command starts its own stdio server; with one it
	// is a second client of the server a TUI is attached to.
	argv := []string{"codex", "app-server"}
	start := c.agent
	if start == nil {
		start = startAgent
		if a.sock != "" {
			start = func([]string, string, io.Writer) (agentProc, error) { return dialAppServer(a.sock) }
		}
	}
	proc, err := start(argv, wd, c.stderr)
	if err != nil {
		return fmt.Errorf("relay appserver: %w", err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	ctx, cancelT := context.WithTimeout(ctx, appServerTimeout)
	defer cancelT()
	runErr := driveAppServer(ctx, appserver.New(proc.r, proc.w), a, wd, c.stdout)
	_ = proc.stop() // the proxy exits when its input closes; its status adds nothing
	return runErr
}

func driveAppServer(ctx context.Context, cl *appserver.Client, a appServerArgs, wd string, out io.Writer) error {
	if err := cl.Initialize(ctx); err != nil {
		return fmt.Errorf("relay appserver: initialize: %w", err)
	}
	thread := a.thread
	if thread == "" {
		id, err := cl.StartThread(ctx, wd)
		if err != nil {
			return fmt.Errorf("relay appserver: thread/start: %w", err)
		}
		thread = id
	}
	if a.text != "" {
		item, err := json.Marshal(map[string]any{
			"type": "message", "role": "user",
			"content": []map[string]string{{"type": "input_text", "text": a.text}},
		})
		if err != nil {
			return err
		}
		if err := cl.InjectItems(ctx, thread, []json.RawMessage{item}); err != nil {
			return fmt.Errorf("relay appserver: thread/inject_items: %w", err)
		}
		fmt.Fprintf(out, "injected 1 item into thread %s\n", thread)
	}
	if a.compact {
		if err := cl.Compact(ctx, thread); err != nil {
			return fmt.Errorf("relay appserver: thread/compact/start: %w", err)
		}
		fmt.Fprintf(out, "compaction started on thread %s\n", thread)
	}
	if r := cl.Reading(thread); r.Tokens > 0 {
		fmt.Fprintf(out, "tokens %d of %d\n", r.Tokens, r.Window)
	}
	return nil
}

// dialAppServer connects to the WebSocket of an app-server's unix socket.
func dialAppServer(sock string) (agentProc, error) {
	conn, err := net.Dial("unix", sock)
	if err != nil {
		return agentProc{}, err
	}
	r, w, err := appserver.NewWebSocket(conn)
	if err != nil {
		conn.Close()
		return agentProc{}, err
	}
	return agentProc{r: r, w: w, stop: w.Close}, nil
}
