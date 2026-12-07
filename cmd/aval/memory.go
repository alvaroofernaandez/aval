package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/memory"
)

const memoryUsage = "usage: aval memory <save TITLE CONTENT [--type T] [--topic KEY] [--scope S] | search WORDS [--type T] [--limit N] | context | summary TEXT | export [FILE] | import FILE> [--project P] [--store sqlite|engram]"

// memoryTimeout bounds one call to the memory tool.
const memoryTimeout = 30 * time.Second

// splitMemoryFlags separates the positional words from the `--name value`
// pairs named in names, wherever they stand.
func splitMemoryFlags(args []string, names ...string) (pos []string, opt map[string]string, ok bool) {
	opt = map[string]string{}
	for i := 0; i < len(args); i++ {
		if !slices.Contains(names, args[i]) {
			pos = append(pos, args[i])
			continue
		}
		if i+1 >= len(args) {
			return nil, nil, false
		}
		opt[args[i]] = args[i+1]
		i++
	}
	return pos, opt, true
}

// memCall is one parsed `aval memory <sub>` call.
type memCall struct {
	ctx     context.Context
	store   memory.Store
	pos     []string
	opt     map[string]string
	project string
	c       cmdIO
}

var memorySubs = map[string]func(memCall) error{
	"save": memorySave, "search": memorySearch, "context": memoryContext,
	"summary": memorySummary, "export": memoryExport, "import": memoryImport,
}

func runMemoryFlags(sub []string, _ uiFlags, c cmdIO) error { return runMemory(sub, c) }

// runMemory runs `aval memory ...` on c.memory, or on the real Engram.
func runMemory(sub []string, c cmdIO) error {
	if len(sub) == 0 {
		return newUsage(memoryUsage)
	}
	run := memorySubs[sub[0]]
	pos, opt, ok := splitMemoryFlags(sub[1:], "--project", "--type", "--topic", "--scope", "--limit", "--store")
	if run == nil || !ok {
		return newUsage(memoryUsage)
	}
	store, closeStore, err := openMemory(c, opt["--store"])
	if err != nil {
		return err
	}
	defer closeStore()
	ctx, cancel := context.WithTimeout(context.Background(), memoryTimeout)
	defer cancel()
	return run(memCall{ctx, store, pos, opt, opt["--project"], c})
}

// openMemory is the store a call runs on: the injected one, else the one
// named by --store or AVAL_MEMORY_STORE ("sqlite", the default, or "engram").
// The own store lives in aval's state dir, never in Engram's data.
func openMemory(c cmdIO, name string) (memory.Store, func(), error) {
	if c.memory != nil {
		return c.memory, func() {}, nil
	}
	if name == "" {
		name = c.env("AVAL_MEMORY_STORE")
	}
	switch name {
	case "engram":
		return memory.NewEngram(""), func() {}, nil
	case "", "sqlite":
		dir, ok := avalStateDir(c.env)
		if !ok {
			return nil, nil, fmt.Errorf("%w: no home directory for aval's state", memory.ErrUnavailable)
		}
		s, err := memory.OpenSQLite(filepath.Join(dir, "memory", "memory.db"))
		if err != nil {
			return nil, nil, err
		}
		return s, func() { s.Close() }, nil
	}
	return nil, nil, newUsage(memoryUsage)
}

func memorySave(m memCall) error {
	if len(m.pos) != 2 {
		return newUsage(memoryUsage)
	}
	o, err := m.store.Save(m.ctx, memory.Observation{Project: m.project, Type: m.opt["--type"], Scope: m.opt["--scope"], Title: m.pos[0], Content: m.pos[1], TopicKey: m.opt["--topic"]})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(m.c.stdout, "saved #%s\n", o.ID)
	return err
}

func memorySearch(m memCall) error {
	if len(m.pos) == 0 {
		return newUsage(memoryUsage)
	}
	limit, _ := strconv.Atoi(m.opt["--limit"])
	found, err := m.store.Search(m.ctx, memory.Query{Text: strings.Join(m.pos, " "), Project: m.project, Type: m.opt["--type"], Limit: limit})
	for _, o := range found {
		fmt.Fprintf(m.c.stdout, "#%s [%s] %s (%s)\n    %s\n", o.ID, o.Type, o.Title, o.Project, o.Content)
	}
	return err
}

func memoryContext(m memCall) error {
	project := m.project
	switch {
	case len(m.pos) == 1 && project == "":
		project = m.pos[0]
	case len(m.pos) > 0:
		return newUsage(memoryUsage)
	}
	out, err := m.store.Context(m.ctx, project)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(m.c.stdout, out)
	return err
}

func memorySummary(m memCall) error {
	if len(m.pos) == 0 {
		return newUsage(memoryUsage)
	}
	o, err := m.store.SessionSummary(m.ctx, m.project, strings.Join(m.pos, " "))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(m.c.stdout, "saved #%s\n", o.ID)
	return err
}

// memoryExport writes JSONL to stdout, or to a new file (never over one).
func memoryExport(m memCall) error {
	if len(m.pos) > 1 {
		return newUsage(memoryUsage)
	}
	all, err := m.store.Export(m.ctx, m.project)
	if err != nil {
		return err
	}
	if len(m.pos) == 0 {
		return memory.WriteJSONL(m.c.stdout, all)
	}
	f, err := os.OpenFile(m.pos[0], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := memory.WriteJSONL(f, all); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, err = fmt.Fprintf(m.c.stdout, "exported %d observations to %s\n", len(all), m.pos[0])
	return err
}

// memoryImport reads a JSONL file, or stdin for "-".
func memoryImport(m memCall) error {
	if len(m.pos) != 1 {
		return newUsage(memoryUsage)
	}
	var in io.Reader = m.c.stdin
	if m.pos[0] != "-" {
		f, err := os.Open(m.pos[0])
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	}
	obs, err := memory.ReadJSONL(in)
	if err != nil {
		return err
	}
	added, err := memory.Import(m.ctx, m.store, obs)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(m.c.stdout, "imported %d of %d observations\n", added, len(obs))
	return err
}
