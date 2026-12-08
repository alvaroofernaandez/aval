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

const insightsHelp = "usage: aval insights [--since 30d] [--project X] [--json] [--out <file>]"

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
// a file only with --out.
func runInsights(args []string, c cmdIO) error {
	fl := newFlagSet("insights", io.Discard)
	since := fl.String("since", "", "only events from the last N hours, days or weeks (12h, 30d, 4w)")
	project := fl.String("project", "", "only projects whose directory name contains this text")
	asJSON := fl.Bool("json", false, "print the report as JSON")
	out := fl.String("out", "", "write the report to this file instead of standard output")
	if err := fl.Parse(args); err != nil || fl.NArg() > 0 {
		return newUsage(insightsHelp)
	}
	opt := transcript.Options{Project: *project}
	if *since != "" {
		t, ok := parseSince(*since, usageNow())
		if !ok {
			return newUsage(insightsHelp)
		}
		opt.Since = t
	}
	home, err := userHomeDir(c.env)
	if err != nil {
		return fmt.Errorf("cannot determine home directory: %w", err)
	}
	var roots []fs.FS
	for _, r := range usage.Roots(c.env, home) {
		if _, err := os.Stat(r.Dir); err == nil && r.Source == "claude" {
			roots = append(roots, os.DirFS(r.Dir))
		}
	}
	rep, err := insights.CollectAll(roots, opt)
	if err != nil {
		return err
	}
	rep.MarkUnused(installedSkillNames(home))
	var buf bytes.Buffer
	if *asJSON {
		err = insights.RenderJSON(&buf, rep)
	} else {
		err = insights.Render(&buf, rep)
	}
	if err != nil {
		return err
	}
	if *out != "" {
		return os.WriteFile(*out, buf.Bytes(), 0o600)
	}
	_, err = c.stdout.Write(buf.Bytes())
	return err
}
