package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/insights"
	"github.com/alvaroofernaandez/aval/internal/agent/skills"
	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
	"github.com/alvaroofernaandez/aval/internal/agent/usage"
)

const insightsHelp = "usage: aval insights [--since 30d] [--project X] [--json] [--out <file>]\n       aval insights --propose [--min-occurrences 3] [--min-sessions 3] [--since 30d] [--project X]\n       aval insights --apply"

var sinceRe = regexp.MustCompile(`^(\d+)([hdw])$`)

// parseSince turns "12h", "30d" or "4w" into the time that far before now.
func parseSince(s string, now time.Time) (time.Time, bool) {
	m := sinceRe.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	n, _ := strconv.Atoi(m[1])
	unit := map[string]time.Duration{"h": time.Hour, "d": 24 * time.Hour, "w": 7 * 24 * time.Hour}[m[2]]
	return now.Add(-time.Duration(n) * unit), true
}

// insightsFlags are the parsed flags of `aval insights`.
type insightsFlags struct {
	since, project, out string
	asJSON              bool
	propose, apply      bool
	th                  insights.Threshold
}

func parseInsightsFlags(args []string) (insightsFlags, bool) {
	var f insightsFlags
	fl := newFlagSet("insights", io.Discard)
	fl.StringVar(&f.since, "since", "", "only events from the last N hours, days or weeks (12h, 30d, 4w)")
	fl.StringVar(&f.project, "project", "", "only projects whose directory name contains this text")
	fl.BoolVar(&f.asJSON, "json", false, "print the report as JSON")
	fl.StringVar(&f.out, "out", "", "write the report to this file instead of standard output")
	fl.BoolVar(&f.propose, "propose", false, "propose lessons for the repeated findings as a patch")
	fl.BoolVar(&f.apply, "apply", false, "show the pending proposal and apply it once confirmed")
	fl.IntVar(&f.th.Occurrences, "min-occurrences", insights.DefaultThreshold.Occurrences, "occurrences a finding needs to be proposed")
	fl.IntVar(&f.th.Sessions, "min-sessions", insights.DefaultThreshold.Sessions, "sessions a finding needs to be proposed")
	if fl.Parse(args) != nil || fl.NArg() > 0 || f.th.Occurrences < 1 || f.th.Sessions < 1 {
		return f, false
	}
	if f.propose && f.apply || (f.propose || f.apply) && (f.asJSON || f.out != "") {
		return f, false
	}
	return f, true
}

// insightsRoots are the Claude Code transcript folders that exist.
func insightsRoots(c cmdIO, home string) []fs.FS {
	var roots []fs.FS
	for _, r := range usage.Roots(c.env, home) {
		if _, err := os.Stat(r.Dir); err == nil && r.Source == "claude" {
			roots = append(roots, os.DirFS(r.Dir))
		}
	}
	return roots
}

// installedSkillNames lists the user and plugin skills that are not switched
// off; project skills depend on the directory and stay out, so the report does
// not change with where the command runs.
func installedSkillNames(home string) []string {
	k := skillsCtx{home: home}
	var names []string
	for _, s := range skills.Discover(k.sources(), k.overrides()) {
		if s.State != skills.Off {
			names = append(names, s.Name)
		}
	}
	return names
}

// runInsights is `aval insights`: a content-free audit of the local Claude
// Code transcripts. It only reads them, never touches the network, and writes
// a file only with --out, --propose (a patch in the cache) or --apply (new
// lesson files, once confirmed).
func runInsights(args []string, c cmdIO) error {
	f, ok := parseInsightsFlags(args)
	if !ok {
		return newUsage(insightsHelp)
	}
	opt := transcript.Options{Project: f.project}
	if f.since != "" {
		t, ok := parseSince(f.since, usageNow())
		if !ok {
			return newUsage(insightsHelp)
		}
		opt.Since = t
	}
	home, err := userHomeDir(c.env)
	if err != nil {
		return fmt.Errorf("cannot determine home directory: %w", err)
	}
	switch {
	case f.apply:
		return insightsApply(c, home)
	case f.propose:
		return insightsPropose(c, home, opt, f.th)
	}
	rep, err := insights.CollectAll(insightsRoots(c, home), opt)
	if err != nil {
		return err
	}
	rep.MarkUnused(installedSkillNames(home))
	var buf bytes.Buffer
	if f.asJSON {
		err = insights.RenderJSON(&buf, rep)
	} else {
		err = insights.Render(&buf, rep)
	}
	if err != nil {
		return err
	}
	if f.out != "" {
		return os.WriteFile(f.out, buf.Bytes(), 0o600)
	}
	_, err = c.stdout.Write(buf.Bytes())
	return err
}
