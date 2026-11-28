package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/mcp"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

const (
	mcpUsage = "usage: aval mcp [--json] [--probe] [--recommend] [--project <dir>] | off <name> | on <name>"
	// mcpProbeTimeout caps one server's probe; mcpProbeParallel is how many run at once.
	mcpProbeTimeout  = 5 * time.Second
	mcpProbeParallel = 4
)

// mcpReport is what `aval mcp --json` prints; the keys are the contract.
type mcpReport struct {
	WindowDays int       `json:"window_days"`
	Estimate   string    `json:"tokens_are"`
	Servers    []mcp.Row `json:"servers"`
	Recommend  []string  `json:"recommend,omitempty"`
}

// mcpSplit separates the positional words from the flags, so a flag may follow the name.
func mcpSplit(args []string) (pos, flags []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		if (a == "--project" || a == "-project") && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return pos, flags
}

// mcpCachePath is ~/.cache/aval/mcp-cost.json, or under XDG_CACHE_HOME.
func mcpCachePath(home string, c cmdIO) string {
	if x := c.env("XDG_CACHE_HOME"); x != "" {
		return filepath.Join(x, "aval", "mcp-cost.json")
	}
	return filepath.Join(home, ".cache", "aval", "mcp-cost.json")
}

// runMCP runs `aval mcp`. Only off and on change anything, and only the list
// of switched-off servers.
func runMCP(args []string, c cmdIO) error {
	fs := newFlagSet("mcp", c.stderr)
	asJSON := fs.Bool("json", false, "print the report as JSON")
	probe := fs.Bool("probe", false, "start each enabled server once to measure its tools")
	recommend := fs.Bool("recommend", false, "list idle servers worth switching off, biggest saving first")
	project := fs.String("project", "", "project whose servers to show (default: the current repository)")
	pos, flags := mcpSplit(args)
	if err := fs.Parse(flags); err != nil {
		return newUsage(mcpUsage)
	}
	home, err := userHomeDir(c.env)
	if err != nil {
		return fmt.Errorf("cannot determine home directory: %w", err)
	}
	if *project == "" {
		*project = projectRoot()
	}
	switch len(pos) {
	case 0:
		return mcpList(home, *project, *asJSON, *probe, *recommend, c)
	case 2:
		if pos[0] == "off" || pos[0] == "on" {
			return mcpSwitch(home, *project, pos[1], pos[0] == "off", c)
		}
	}
	return newUsage(mcpUsage)
}

func mcpRows(home, project string, probe bool, c cmdIO) ([]mcp.Row, error) {
	servers, err := mcp.List(home, project)
	if err != nil {
		return nil, err
	}
	calls, err := mcp.CountCalls([]string{filepath.Join(home, ".claude", "projects")}, time.Now().AddDate(0, 0, -skillsWindowDays))
	if err != nil {
		return nil, err
	}
	cache := mcp.LoadCache(mcpCachePath(home, c))
	if probe {
		var todo []mcp.Server
		for _, s := range servers {
			if _, ok := cache.Get(s); !ok && s.Enabled && s.Scope != mcp.ScopeConnector {
				todo = append(todo, s)
			}
		}
		for key, cost := range mcp.ProbeAll(context.Background(), todo, mcpProbeTimeout, mcpProbeParallel) {
			for _, s := range todo {
				if mcp.Key(s) == key {
					cache.Put(s, cost)
				}
			}
		}
		if len(todo) > 0 {
			if err := cache.Save(); err != nil {
				fmt.Fprintln(c.stderr, "warning: could not save the cost cache:", err)
			}
		}
	}
	rows := make([]mcp.Row, 0, len(servers))
	for _, s := range servers {
		cost, ok := cache.Get(s)
		if !ok {
			cost = mcp.Cost{Status: mcp.StatusNoData}
		}
		rows = append(rows, mcp.Row{Server: s, Cost: cost, Calls: mcp.CallsFor(calls, s)})
	}
	return rows, nil
}

func mcpList(home, project string, asJSON, probe, recommend bool, c cmdIO) error {
	rows, err := mcpRows(home, project, probe, c)
	if err != nil {
		return err
	}
	rep := mcpReport{WindowDays: skillsWindowDays, Estimate: "estimate: bytes/4 of the tool list, not a tokenizer count", Servers: rows}
	recs := mcp.Recommend(rows)
	if recommend {
		for _, r := range recs {
			rep.Recommend = append(rep.Recommend, r.Name)
		}
	}
	if asJSON {
		return writeJSON(c.stdout, rep)
	}
	ui, err := langOnlySettings(uiFlags{}, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	var out [][2]string
	for _, r := range rows {
		out = append(out, [2]string{r.Name, mcpRowText(tr, r)})
	}
	if err := writeRows(c.stdout, out); err != nil {
		return err
	}
	if recommend {
		return mcpRecommendText(tr, recs, c)
	}
	_, err = fmt.Fprintln(c.stdout, tr.T("cli.mcp.note", i18n.Args{"days": skillsWindowDays}))
	return err
}

func mcpRowText(tr i18n.Translator, r mcp.Row) string {
	state := "on"
	if !r.Enabled {
		state = "off"
	}
	args := i18n.Args{"scope": r.Scope, "state": state, "tokens": r.Cost.Tokens, "tools": r.Cost.Tools, "calls": r.Calls}
	if r.Cost.Status != mcp.StatusOK {
		return tr.T("cli.mcp.row.nocost", args)
	}
	return tr.T("cli.mcp.row", args)
}

func mcpRecommendText(tr i18n.Translator, recs []mcp.Row, c cmdIO) error {
	if len(recs) == 0 {
		_, err := fmt.Fprintln(c.stdout, tr.T("cli.mcp.recommend.none", nil))
		return err
	}
	fmt.Fprintln(c.stdout, tr.T("cli.mcp.recommend.head", i18n.Args{"days": skillsWindowDays}))
	for _, r := range recs {
		fmt.Fprintln(c.stdout, tr.T("cli.mcp.recommend.row", i18n.Args{"name": r.Name, "tokens": r.Cost.Tokens}))
	}
	return nil
}

func mcpSwitch(home, project, name string, off bool, c cmdIO) error {
	changed, err := mcp.Switch(home, project, name, off)
	if err != nil {
		return err
	}
	ui, err := langOnlySettings(uiFlags{}, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	state := "on"
	if off {
		state = "off"
	}
	args := i18n.Args{"name": name, "state": state}
	msg := tr.T("cli.mcp.switched", args)
	if !changed {
		msg = tr.T("cli.mcp.unchanged", args)
	}
	_, err = fmt.Fprintln(c.stdout, msg)
	return err
}
