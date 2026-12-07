package main

import (
	"fmt"
	"slices"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg/claude"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// runSyncMCP is `aval sync`, then the registration of aval's MCP servers with
// Claude Code through its own CLI, which owns ~/.claude.json. --check changes
// nothing, and a dry run only prints the plan.
func runSyncMCP(repo, home string, args []string, dryRun bool, c cmdIO, tr i18n.Translator) error {
	if err := runSync(repo, home, args, dryRun, c.stdout, tr); err != nil || slices.Contains(args, "--check") {
		return err
	}
	dry := dryRun || slices.Contains(args, "--dry-run")
	cfg, err := agentcfg.Load(repo)
	if err != nil {
		fmt.Fprintln(c.stderr, "warning: MCP registration skipped:", err)
		return nil
	}
	var cli claude.CLI
	if bin := claude.FindCLI(c.env("PATH")); bin != "" {
		cli = claude.ExecCLI(bin)
	} else if !dry {
		return nil // no Claude Code on this machine: nothing to register with
	}
	done, err := claude.RegisterMCP(cli, cfg.MCP.Servers, cfg.MCP.Denied, dry)
	for _, o := range done {
		fmt.Fprintln(c.stdout, mcpOutcomeText(tr, o, dry))
	}
	return err
}

func mcpOutcomeText(tr i18n.Translator, o claude.MCPOutcome, dry bool) string {
	args := i18n.Args{"name": o.Name}
	switch {
	case o.Action == claude.MCPKeep:
		return tr.T("cli.sync.mcp.keep", args)
	case o.Action == claude.MCPConflict:
		return tr.T("cli.sync.mcp.conflict", args)
	case dry:
		return tr.T("cli.sync.mcp.register.would", args)
	}
	return tr.T("cli.sync.mcp.register", args)
}
