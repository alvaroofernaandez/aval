package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/agent/history"
	"github.com/alvaroofernaandez/aval/internal/agent/usage"
	"github.com/alvaroofernaandez/aval/internal/appdirs"
	"github.com/alvaroofernaandez/aval/internal/relay"
)

const historyHelp = "usage: aval history <query> [--project X] [--since 90d] [--limit 10] [--json]"

// errNoHistory is a search with no matching session: exit 1 and a message.
var errNoHistory = errors.New("no session matches that query")

// historySplit separates the words of the query from the flags, so a flag may
// follow or precede the query.
func historySplit(args []string) (words, flags []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			words = append(words, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if (name == "project" || name == "since" || name == "limit") && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return words, flags
}

// historyQuery parses the arguments of `aval history`; any problem is a usage error.
func historyQuery(args []string) (history.Query, bool, error) {
	words, rest := historySplit(args)
	fl := newFlagSet("history", io.Discard)
	project := fl.String("project", "", "only sessions whose project or directory contains this text")
	since := fl.String("since", "", "only sessions active in the last N hours, days or weeks (12h, 90d, 4w)")
	limit := fl.Int("limit", history.DefaultLimit, "most results to print")
	asJSON := fl.Bool("json", false, "print the results as JSON")
	if err := fl.Parse(rest); err != nil || fl.NArg() > 0 || len(words) == 0 || *limit < 1 {
		return history.Query{}, false, newUsage(historyHelp)
	}
	q := history.Query{Text: strings.Join(words, " "), Project: *project, Limit: *limit}
	if *since != "" {
		t, ok := parseSince(*since, usageNow())
		if !ok {
			return history.Query{}, false, newUsage(historyHelp)
		}
		q.Since = t
	}
	return q, *asJSON, nil
}

// historyRoots are the Claude Code transcript directories that exist here.
func historyRoots(c cmdIO, home string) []history.Root {
	var roots []history.Root
	for _, r := range usage.Roots(c.env, home) {
		if _, err := os.Stat(r.Dir); err == nil && r.Source == "claude" {
			roots = append(roots, history.Root{Name: r.Dir, FS: os.DirFS(r.Dir)})
		}
	}
	return roots
}

// historyCachePath is aval/history.idx under the cache base of internal/appdirs.
func historyCachePath(home string, c cmdIO) string {
	return filepath.Join(appdirs.Env{Getenv: c.env, Home: home, GOOS: runtime.GOOS}.Cache(), "aval", "history.idx")
}

// runHistory is `aval history`: a fuzzy search across the past sessions of
// every project. It reads the transcripts, keeps its index in the cache
// directory and writes nothing else; it never touches the network.
func runHistory(args []string, c cmdIO) error {
	q, asJSON, err := historyQuery(args)
	if err != nil {
		return err
	}
	home, err := userHomeDir(c.env)
	if err != nil {
		return fmt.Errorf("cannot determine home directory: %w", err)
	}
	idx, _, err := history.Update(historyRoots(c, home), historyCachePath(home, c), relay.Redact)
	if err != nil && c.stderr != nil { // the cache is only an optimization
		fmt.Fprintln(c.stderr, "warning: cannot save the history index:", err)
	}
	results := history.Search(idx, q)
	if len(results) == 0 {
		return errNoHistory
	}
	if asJSON {
		return writeJSON(c.stdout, results)
	}
	return writeHistory(c.stdout, results)
}

// writeHistory prints each result as a numbered block: project and date, the
// first prompt, then the command that resumes it.
func writeHistory(w io.Writer, rs []history.Result) error {
	for i, r := range rs {
		if _, err := fmt.Fprintf(w, "%d. %s  %s\n   %s\n   %s\n", i+1, r.Project, r.Last.Format("2006-01-02"), r.Excerpt, r.Resume); err != nil {
			return err
		}
	}
	return nil
}
