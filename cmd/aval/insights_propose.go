package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/agent/insights"
	"github.com/alvaroofernaandez/aval/internal/agent/lessons"
	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
	"github.com/alvaroofernaandez/aval/internal/appdirs"
	"github.com/alvaroofernaandez/aval/internal/relay"
)

var (
	errNoProposal     = errors.New("insights: no pending proposal, run `aval insights --propose` first")
	errNoLessonFolder = errors.New("insights: config/claude/lessons does not exist here, run --apply from the repository that holds your lessons")
)

const lessonFolder = "config/claude/lessons"

// proposalsDir is aval/proposals under the cache base of internal/appdirs.
func proposalsDir(c cmdIO, home string) string {
	return filepath.Join(appdirs.Env{Getenv: c.env, Home: home, GOOS: runtime.GOOS}.Cache(), "aval", "proposals")
}

// readSuppressed is the set of findings the person rejected.
func readSuppressed(dir string) map[string]bool {
	out := map[string]bool{}
	b, _ := os.ReadFile(filepath.Join(dir, "suppressed.txt"))
	for _, k := range strings.Fields(string(b)) {
		out[k] = true
	}
	return out
}

func suppress(dir string, keys []string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "suppressed.txt"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(strings.Join(keys, "\n") + "\n"); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// vetDraft checks a draft with the lesson validation and runs the lesson
// against the calls that originated it plus one that must stay quiet.
func vetDraft(d insights.Draft) (lessons.Spec, error) {
	spec := lessons.Spec{Paths: d.Paths, Commands: d.Commands, Body: d.Body}
	if err := lessons.Validate(spec); err != nil {
		return spec, err
	}
	l, ok := lessons.Parse(d.Name, lessons.Render(spec))
	if !ok {
		return spec, lessons.ErrNoTrigger
	}
	raw, err := json.Marshal(draftPayloads(d))
	if err != nil {
		return spec, err
	}
	_, err = lessons.Test(l, raw)
	return spec, err
}

// draftPayloads are PreToolUse payloads of the calls behind d and a control
// call no sane trigger matches.
func draftPayloads(d insights.Draft) []map[string]any {
	var out []map[string]any
	for _, s := range d.Samples {
		out = append(out, payloadOf(s.Tool, s.Target))
	}
	control := "/aval-control/probe.txt"
	tool := "Edit"
	if len(d.Commands) > 0 {
		control, tool = "aval-control-probe", "Bash"
	}
	return append(out, payloadOf(tool, control))
}

func payloadOf(tool, target string) map[string]any {
	in := map[string]any{"file_path": target}
	if tool == "Bash" {
		in = map[string]any{"command": target}
	}
	return map[string]any{"tool_name": tool, "tool_input": in}
}

// proposal is the outcome of vetting drafts.
type proposal struct {
	files   []insights.File
	keys    []string
	drafts  []insights.Draft
	dropped []string
}

func buildProposal(drafts []insights.Draft, suppressed map[string]bool) proposal {
	var p proposal
	for _, d := range drafts {
		path := lessonFolder + "/" + d.Name + ".md"
		if _, err := os.Stat(path); err == nil || suppressed[d.Key] {
			continue // already a lesson, or rejected before
		}
		spec, err := vetDraft(d)
		if err != nil {
			p.dropped = append(p.dropped, d.Key+": "+firstLine(err.Error()))
			continue
		}
		p.files = append(p.files, insights.File{Path: path, Content: lessons.Render(spec)})
		p.keys = append(p.keys, d.Key)
		p.drafts = append(p.drafts, d)
	}
	return p
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }

func insightsPropose(c cmdIO, home string, opt transcript.Options, th insights.Threshold) error {
	_, drafts, err := insights.CollectDrafts(insightsRoots(c, home), opt, th)
	if err != nil {
		return err
	}
	dir := proposalsDir(c, home)
	p := buildProposal(drafts, readSuppressed(dir))
	if len(p.files) == 0 {
		fmt.Fprintf(c.stdout, "not enough evidence to propose a lesson: a finding needs %d occurrences across %d sessions and a trigger to match.\n", th.Occurrences, th.Sessions)
		for _, d := range p.dropped {
			fmt.Fprintf(c.stdout, "discarded %s\n", d)
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, usageNow().Format("2006-01-02")+".patch")
	if err := os.WriteFile(path, []byte(insights.BuildPatch(p.files, p.keys)), 0o600); err != nil {
		return err
	}
	printSummary(c.stdout, p, path)
	return nil
}

func printSummary(w io.Writer, p proposal, path string) {
	fmt.Fprintf(w, "proposed %d lesson(s) in %s\n", len(p.files), path)
	for _, d := range p.drafts {
		fmt.Fprintf(w, "  %s  %s  %d occurrences in %d sessions\n", d.Name, d.Key, d.Occurrences, d.Sessions)
		s := d.Samples[0]
		fmt.Fprintf(w, "    %s  %s  %s\n", s.Session, s.Time.Format("2006-01-02"), snippet(s.Target))
	}
	for _, d := range p.dropped {
		fmt.Fprintf(w, "discarded %s\n", d)
	}
	fmt.Fprintln(w, "review it, then run: aval insights --apply")
}

// snippet is the first line of a call target with credential shapes masked,
// cut to 80 characters.
func snippet(s string) string {
	s = relay.Redact(firstLine(s))
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "..."
	}
	return s
}

// latestProposal is the newest pending patch in dir.
func latestProposal(dir string) (string, error) {
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".patch") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return "", errNoProposal
	}
	sort.Strings(names)
	return filepath.Join(dir, names[len(names)-1]), nil
}

func insightsApply(c cmdIO, home string) error {
	dir := proposalsDir(c, home)
	path, err := latestProposal(dir)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	p, err := insights.ParsePatch(string(raw))
	if err != nil {
		return err
	}
	if err := checkTargets(p.Files); err != nil {
		return err
	}
	fmt.Fprint(c.stdout, string(raw))
	fmt.Fprintf(c.stdout, "\napply %d lesson(s) to %s? Nothing is committed. [y/N] ", len(p.Files), lessonFolder)
	answer, _ := bufio.NewReader(c.stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return applyFiles(c, p.Files, path)
	case "n", "no":
		if err := suppress(dir, p.Keys); err != nil {
			return err
		}
		fmt.Fprintln(c.stdout, "rejected: these findings will not be proposed again")
		return os.Rename(path, strings.TrimSuffix(path, ".patch")+".rejected")
	}
	fmt.Fprintln(c.stdout, "nothing applied; the proposal stays pending")
	return nil
}

// checkTargets refuses a proposal that would overwrite a lesson, break the
// lesson validation or land outside an existing lesson folder.
func checkTargets(files []insights.File) error {
	if st, err := os.Stat(lessonFolder); err != nil || !st.IsDir() {
		return errNoLessonFolder
	}
	for _, f := range files {
		spec, ok := lessons.ParseSpec(f.Content)
		if !ok {
			return lessons.ErrNoTrigger
		}
		if err := lessons.Validate(spec); err != nil {
			return err
		}
		if _, err := os.Lstat(f.Path); err == nil {
			return &os.PathError{Op: "apply", Path: f.Path, Err: os.ErrExist}
		}
	}
	return nil
}

// applyFiles creates the files, none replaced, and removes what it created if
// one fails. The patch is renamed so it is not applied twice.
func applyFiles(c cmdIO, files []insights.File, patch string) error {
	var made []string
	for _, f := range files {
		if err := writeLesson(f.Path, f.Content, false); err != nil {
			for _, m := range made {
				os.Remove(m)
			}
			return err
		}
		made = append(made, f.Path)
		fmt.Fprintf(c.stdout, "created %s\n", f.Path)
	}
	fmt.Fprintln(c.stdout, "nothing was committed: review the files, then commit them yourself")
	return os.Rename(patch, strings.TrimSuffix(patch, ".patch")+".applied")
}
