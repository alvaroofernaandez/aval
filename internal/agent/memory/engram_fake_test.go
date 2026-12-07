package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// fakeEngram simulates the engram binary (v3.7 output formats) on top of
// Memory, and records every call's env to prove none reaches the real store.
type fakeEngram struct {
	mem   Memory
	mu    sync.Mutex
	calls [][]string // args of every call
	envs  [][]string
}

func (f *fakeEngram) runner() Runner {
	return func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		f.mu.Lock()
		f.calls = append(f.calls, args)
		f.envs = append(f.envs, env)
		f.mu.Unlock()
		return f.exec(ctx, args)
	}
}

// flags parses `--name value` pairs and the bare flags in bare.
func flags(args []string, bare ...string) (pos []string, kv map[string]string) {
	kv = map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case slices.Contains(bare, a):
			kv[a] = "true"
		case strings.HasPrefix(a, "--") && i+1 < len(args):
			kv[a] = args[i+1]
			i++
		default:
			pos = append(pos, a)
		}
	}
	return pos, kv
}

func (f *fakeEngram) exec(ctx context.Context, args []string) ([]byte, error) {
	pos, kv := flags(args[1:], "--all")
	switch args[0] {
	case "save":
		o, err := f.mem.Save(ctx, Observation{Title: pos[0], Content: pos[1], Type: kv["--type"], Project: kv["--project"], Scope: kv["--scope"], TopicKey: kv["--topic"]})
		if err != nil {
			return nil, err
		}
		return fmt.Appendf(nil, "Memory saved: #%s %q (%s)\n", o.ID, o.Title, o.Type), nil
	case "search":
		limit, _ := strconv.Atoi(kv["--limit"])
		got, _ := f.mem.Search(ctx, Query{Text: pos[0], Project: kv["--project"], Type: kv["--type"], Limit: limit})
		if len(got) == 0 {
			return fmt.Appendf(nil, "No memories found for: %q\n", pos[0]), nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Found %d memories:\n\n", len(got))
		for i, o := range got {
			c := o.Content
			if len(c) > 300 {
				c = c[:300] + "..."
			}
			fmt.Fprintf(&b, "[%d] #%s (%s) — %s\n    %s\n    2026-12-07 14:09:38 | project: %s | scope: %s\n\n", i+1, o.ID, o.Type, o.Title, c, o.Project, o.Scope)
		}
		return []byte(b.String()), nil
	case "context":
		out, _ := f.mem.Context(ctx, kv["--project"])
		if len(pos) > 0 {
			out, _ = f.mem.Context(ctx, pos[0])
		}
		return []byte("## Memory from Previous Sessions\n\n### Recent Observations\n" + out), nil
	case "export":
		all, _ := f.mem.Export(ctx, kv["--project"])
		if kv["--project"] != "" && len(all) == 0 {
			return nil, fmt.Errorf("engram: unknown project: %s", kv["--project"])
		}
		var doc engramExport
		for _, o := range all {
			id, _ := strconv.Atoi(o.ID)
			doc.Observations = append(doc.Observations, engramRecord{ID: id, Project: o.Project, Type: o.Type, Scope: o.Scope, Title: o.Title, Content: o.Content, TopicKey: o.TopicKey})
		}
		b, _ := json.Marshal(doc)
		return []byte("Exported to " + pos[0] + "\n"), os.WriteFile(pos[0], b, 0o600)
	}
	return nil, fmt.Errorf("unknown command %q", args[0])
}
