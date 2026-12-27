package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/config"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// installOpts are the flags install understands. They are accepted after the
// subcommand (`aval install --yes`) and, for scripts written before install
// was a subcommand, as global flags (`aval --yes`).
type installOpts struct {
	dryRun, yes, copy bool
	profile           string
}

type command struct{ name, args, group string }

// usageGroups is the order of the headings in the usage text.
var usageGroups = []string{"Setup", "Health", "Undo", "Agent tooling", "Plumbing"}

// commands is the single list of subcommands: the usage text is rendered from
// it and anything not in it is rejected before the repository is looked up.
var commands = []command{
	{"install", "[--dry-run] [--yes] [--copy] [--profile NAME]", "Setup"},
	{"profiles", "", "Setup"},
	{"update", "[--dry-run] [--channel stable|main] [--check] [--rollback] [--skip-attestation]", "Setup"},
	{"doctor", "[--fix] [--json]", "Health"},
	{"sync", "[--dry-run]", "Setup"},
	{"rules", "sync [--check]", "Agent tooling"},
	{"budget", "[--json]", "Health"},
	{"bench", "[context] [--runs N] [--only zsh|hooks|statusline|doctor|sync] [--json]", "Health"},
	{"usage", "[--by project|session|day|consumer] [--window 5h|7d] [--json] [--check]", "Health"},
	{"insights", "[--since 30d] [--project X] [--json] [--out <file>] | --propose | --apply", "Health"},
	{"history", "<query> [--project X] [--since 90d] [--limit 10] [--json]", "Health"},
	{"agents", "matrix [--json]", "Agent tooling"},
	{"skills", "[--json] | new <name> | move <name> --to global|project | off|on <name>", "Agent tooling"},
	{"mcp", "[--json] [--probe] [--recommend] [--project DIR] | off|on <name>", "Agent tooling"},
	{"shot", "<url | file.html> [--widths=390,768,1440] [--out=dir]", "Agent tooling"},
	{"deps", "[--json] [--layer harness|agent|env]", "Health"},
	{"bugreport", "[--out FILE] [--preview] [--no-logs]", "Health"},
	{"lint", "[path] [--json]", "Health"},
	{"eval", "[--suite X] [--json]", "Health"},
	{"init", "[--dry-run]", "Setup"},
	{"review", "assess [--base] [--json]", "Agent tooling"},
	{"config", "[list | get <key> | set <key> <value> | path]", "Setup"},
	{"restore", "[--list | latest | <id> | --pin <id>]", "Undo"},
	{"generations", "<build | list | diff <a> <b> | activate <id> | rollback [<id>]> [--json]", "Undo"},
	{"uninstall", "[--dry-run] [--yes]", "Undo"},
	{"dev", "[run | diff | check | docs | reset | ls | rm | project]", "Setup"},
	{"hook", "<lessons|plan-gate|pre-push|...>", "Plumbing"},
	{"statusline", "", "Plumbing"},
	{"relay", "<subcommand>", "Plumbing"},
	{"acp", "-- <agent command...>", "Plumbing"},
	{"job", "run [--] <command...> | attach|status|tail|kill <id> | list [--json]", "Agent tooling"},
	{"secrets", "<subcommand>", "Plumbing"},
	{"run", "--task <file.md[#T3]> [--agent cmd] | --list | --stop <id> | --clean", "Agent tooling"},
	{"ctl", "serve | run [--bg] <cmd...> | send <id> <text> | wait [--timeout d] <id> | ls [--json] | kill <id>", "Plumbing"},
	{"guard", "list | protect <path> | level <rule> deny|ask|allow | allow <command>", "Agent tooling"},
	{"notes", "[add decision|gotcha|next <text> [--evidence <path>]]", "Agent tooling"},
	{"standup", "--json [--since 24h] [DIR...]", "Agent tooling"},
	{"lesson", "add NAME [--paths GLOB] [--commands REGEX] [--body-file F] [--payload F] [--force] | test NAME --payload F | list", "Agent tooling"},
	{"memory", "<save|search|context|summary|export|import> ...", "Agent tooling"},
	{"context", "floor [--session <id>] [--project-dir <dir>]", "Health"},
	{"tmux", "<helper>", "Plumbing"},
	{"macos", "<helper>", "Plumbing"},
	{"reap-orphan-tests", "[--min-age] [--dry-run]", "Plumbing"},
	{"heavy", "run [--] <command...> | status | watch [--once] [--dry-run] | install", "Agent tooling"},
	{"kiri", "up", "Plumbing"},
	{"docker", "cleanup [--dry-run]", "Plumbing"},
	{"deck", "<build|check|example> ...", "Agent tooling"},
	{"pdf", "<init|assets> ...", "Agent tooling"},
	{"release", "<status|next|patch|minor|major|rc|beta|promote|notes>", "Agent tooling"},
	{"version", "", "Health"},
	{"help", "", "Health"},
}

func knownCommand(name string) bool {
	for _, c := range commands {
		if c.name == name {
			return true
		}
	}
	return false
}

// printUsage renders the usage for this build in the language the environment
// and the config file select, noting a missing config.
func printUsage(w io.Writer, getenv func(string) string) { printUsageFor(w, getenv, "") }

// printUsageFor is printUsage with the --lang value: a flag that names no
// language is skipped, since the usage is also what a bad flag prints.
func printUsageFor(w io.Writer, getenv func(string) string, langFlag string) {
	renderUsage(w, i18n.New(usageLang(getenv, langFlag)), currentBuild().Version, configExists(getenv))
}

// usageLang resolves the language without a warning for a bad config value:
// the usage must print wherever the person is stuck.
func usageLang(getenv func(string) string, langFlag string) i18n.Lang {
	if config.Validate("language", langFlag) != "" {
		langFlag = ""
	}
	f, _, _ := config.Load("")
	if home, err := userHomeDir(getenv); err == nil {
		if loaded, _, err := config.Load(config.Path(getenv, home, runtime.GOOS)); err == nil {
			f = loaded
		}
	}
	return resolveLang(f, langFlag, getenv)
}

// configExists reports whether aval's config file is on disk.
func configExists(getenv func(string) string) bool {
	home, err := userHomeDir(getenv)
	if err != nil {
		return true // cannot tell, so do not nag
	}
	_, err = os.Stat(config.Path(getenv, home, runtime.GOOS))
	return err == nil
}

// groupLabel is the heading of a usage group in tr's language. The group ids
// in usageGroups stay English: they are keys, not text.
func groupLabel(tr i18n.Translator, group string) string {
	switch group {
	case "Setup":
		return tr.T("cli.usage.group.setup", nil)
	case "Health":
		return tr.T("cli.usage.group.health", nil)
	case "Undo":
		return tr.T("cli.usage.group.undo", nil)
	case "Agent tooling":
		return tr.T("cli.usage.group.agent", nil)
	case "Plumbing":
		return tr.T("cli.usage.group.plumb", nil)
	}
	return group
}

// commandSummaries maps a command to the catalog key of its one-line
// description. The values are i18n.Key literals so the catalog tests count
// them as uses.
var commandSummaries = map[string]string{
	"install":           i18n.Key("cli.usage.cmd.install"),
	"update":            i18n.Key("cli.usage.cmd.update"),
	"doctor":            i18n.Key("cli.usage.cmd.doctor"),
	"sync":              i18n.Key("cli.usage.cmd.sync"),
	"rules":             i18n.Key("cli.usage.cmd.rules"),
	"budget":            i18n.Key("cli.usage.cmd.budget"),
	"bench":             i18n.Key("cli.usage.cmd.bench"),
	"usage":             i18n.Key("cli.usage.cmd.usage"),
	"insights":          i18n.Key("cli.usage.cmd.insights"),
	"history":           i18n.Key("cli.usage.cmd.history"),
	"deps":              i18n.Key("cli.usage.cmd.deps"),
	"bugreport":         i18n.Key("cli.usage.cmd.bugreport"),
	"lint":              i18n.Key("cli.usage.cmd.lint"),
	"eval":              i18n.Key("cli.usage.cmd.eval"),
	"init":              i18n.Key("cli.usage.cmd.init"),
	"agents":            i18n.Key("cli.usage.cmd.agents"),
	"skills":            i18n.Key("cli.usage.cmd.skills"),
	"mcp":               i18n.Key("cli.usage.cmd.mcp"),
	"shot":              i18n.Key("cli.usage.cmd.shot"),
	"relay":             i18n.Key("cli.usage.cmd.relay"),
	"acp":               i18n.Key("cli.usage.cmd.acp"),
	"job":               i18n.Key("cli.usage.cmd.job"),
	"secrets":           i18n.Key("cli.usage.cmd.secrets"),
	"ctl":               i18n.Key("cli.usage.cmd.ctl"),
	"run":               i18n.Key("cli.usage.cmd.run"),
	"notes":             i18n.Key("cli.usage.cmd.notes"),
	"standup":           i18n.Key("cli.usage.cmd.standup"),
	"lesson":            i18n.Key("cli.usage.cmd.lesson"),
	"memory":            i18n.Key("cli.usage.cmd.memory"),
	"guard":             i18n.Key("cli.usage.cmd.guard"),
	"context":           i18n.Key("cli.usage.cmd.context"),
	"review":            i18n.Key("cli.usage.cmd.review"),
	"config":            i18n.Key("cli.usage.cmd.config"),
	"restore":           i18n.Key("cli.usage.cmd.restore"),
	"generations":       i18n.Key("cli.usage.cmd.generations"),
	"uninstall":         i18n.Key("cli.usage.cmd.uninstall"),
	"profiles":          i18n.Key("cli.usage.cmd.profiles"),
	"dev":               i18n.Key("cli.usage.cmd.dev"),
	"hook":              i18n.Key("cli.usage.cmd.hook"),
	"statusline":        i18n.Key("cli.usage.cmd.statusline"),
	"tmux":              i18n.Key("cli.usage.cmd.tmux"),
	"macos":             i18n.Key("cli.usage.cmd.macos"),
	"reap-orphan-tests": i18n.Key("cli.usage.cmd.reap"),
	"heavy":             i18n.Key("cli.usage.cmd.heavy"),
	"kiri":              i18n.Key("cli.usage.cmd.kiri"),
	"docker":            i18n.Key("cli.usage.cmd.docker"),
	"deck":              i18n.Key("cli.usage.cmd.deck"),
	"pdf":               i18n.Key("cli.usage.cmd.pdf"),
	"release":           i18n.Key("cli.usage.cmd.release"),
	"version":           i18n.Key("cli.usage.cmd.version"),
	"help":              i18n.Key("cli.usage.cmd.help"),
}

// commandSummary is the one-line description of a command in tr's language.
func commandSummary(tr i18n.Translator, name string) string {
	key, ok := commandSummaries[name]
	if !ok {
		return ""
	}
	return tr.T(key, nil)
}

// renderUsage writes the plain-text usage. configured is false on a first
// run, which adds the install hint at the end.
func renderUsage(w io.Writer, tr i18n.Translator, version string, configured bool) {
	fmt.Fprintf(w, "aval %s\n%s\n\n", version, tr.T("cli.usage.tagline", nil))
	fmt.Fprintf(w, "%s\n\n", tr.T("cli.usage.about", nil))
	fmt.Fprintf(w, "%s\n  %s\n", tr.T("cli.usage.heading", nil), tr.T("cli.usage.invocation", nil))
	width := 0
	for _, c := range commands {
		width = max(width, len(c.name))
	}
	for _, g := range usageGroups {
		fmt.Fprintf(w, "\n%s\n", groupLabel(tr, g))
		if g == "Plumbing" {
			fmt.Fprintf(w, "  %s\n", tr.T("cli.usage.plumbing", nil))
		}
		for _, c := range commands {
			if c.group != g {
				continue
			}
			fmt.Fprintf(w, "  aval %-*s  %s\n", width, c.name, commandSummary(tr, c.name))
			if c.args != "" {
				fmt.Fprintf(w, "       %-*s    %s\n", width, "", c.args)
			}
		}
	}
	fmt.Fprintf(w, "\n%s\n", tr.T("cli.usage.flags", nil))
	for _, f := range []struct{ flag, desc string }{
		{"--repo <path>", tr.T("cli.usage.flag.repo", nil)},
		{"--theme <name>", tr.T("cli.usage.flag.theme", nil)},
		{"--plain", tr.T("cli.usage.flag.plain", nil)},
		{"--lang <code>", tr.T("cli.usage.flag.lang", nil)},
	} {
		fmt.Fprintf(w, "  %-15s %s\n", f.flag, f.desc)
	}
	fmt.Fprintf(w, "\n%s\n\n%s\n", tr.T("cli.usage.settings", nil), tr.T("cli.usage.repo", nil))
	if !configured {
		fmt.Fprintf(w, "\n%s\n", tr.T("cli.usage.first_run", nil))
	}
}

// parseInstallArgs reads install's flags from the arguments after the
// subcommand, on top of any given as global flags.
func parseInstallArgs(base installOpts, args []string) (installOpts, error) {
	o := base
	fs := installFlagSet(&o, base)

	const usage = "usage: aval install [--dry-run] [--yes] [--copy] [--profile NAME]"
	if err := fs.Parse(args); err != nil {
		return base, &usageError{msg: usage + ": " + err.Error(), err: err}
	}
	if fs.NArg() > 0 {
		return base, newUsage(fmt.Sprintf("%s: unexpected argument %q", usage, strings.Join(fs.Args(), " ")))
	}
	return o, nil
}
