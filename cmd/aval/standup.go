package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	corerun "github.com/alvaroofernaandez/aval/internal/core/run"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
)

const standupUsage = "usage: aval standup --json [--since 24h] [DIR...]"

// errStandupNotRepo is a standup folder that is not inside a git repository.
var errStandupNotRepo = errors.New("standup: not a git repository")

type standupCommit struct {
	Hash    string `json:"hash"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

type standupTask struct {
	File string `json:"file"`
	ID   string `json:"id"`
	Text string `json:"text"`
}

type standupNote struct {
	Date string `json:"date"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type standupRepo struct {
	Name    string          `json:"name"`
	Commits []standupCommit `json:"commits"`
	Tasks   []standupTask   `json:"tasks"`
	Notes   []standupNote   `json:"notes"`
}

type standupReport struct {
	Since string        `json:"since"`
	Repos []standupRepo `json:"repos"`
}

// parseStandupArgs reads the flags and the folders, in any order.
func parseStandupArgs(args []string) (window time.Duration, dirs []string, err error) {
	fs := newFlagSet("standup", io.Discard)
	asJSON := fs.Bool("json", false, "print the report as JSON")
	since := fs.Duration("since", 24*time.Hour, "length of the commit window")
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return 0, nil, &usageError{msg: standupUsage + ": " + err.Error(), err: err}
		}
		if fs.NArg() == 0 {
			break
		}
		dirs, args = append(dirs, fs.Arg(0)), fs.Args()[1:]
	}
	if !*asJSON {
		return 0, nil, newUsage(standupUsage)
	}
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	return *since, dirs, nil
}

// runStandup is `aval standup --json [--since 24h] [DIR...]`: the commits of
// the window, the open items of odd/tasks and the repo notes of each repo.
// It reads local state only: git log and files, no network.
func runStandup(args []string, now time.Time, c cmdIO) error {
	window, dirs, err := parseStandupArgs(args)
	if err != nil {
		return err
	}
	cutoff := now.Add(-window)
	rep := standupReport{Since: cutoff.UTC().Format(time.RFC3339), Repos: []standupRepo{}}
	for _, d := range dirs {
		r, err := standupOf(d, cutoff)
		if err != nil {
			return err
		}
		rep.Repos = append(rep.Repos, r)
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	_, err = c.stdout.Write(append(b, '\n'))
	return err
}

func runStandupFlags(sub []string, _ uiFlags, c cmdIO) error { return runStandup(sub, time.Now(), c) }

func standupOf(dir string, since time.Time) (standupRepo, error) {
	root := facts.Root(dir)
	if root == "" {
		return standupRepo{}, fmt.Errorf("%w: %s", errStandupNotRepo, dir)
	}
	commits, err := standupCommits(root, since)
	if err != nil {
		return standupRepo{}, err
	}
	r := standupRepo{Name: filepath.Base(root), Commits: commits, Tasks: standupTasks(root), Notes: []standupNote{}}
	ns, _ := readNotes(root)
	for _, n := range ns {
		r.Notes = append(r.Notes, standupNote{Date: n.Date.Format(time.DateOnly), Kind: n.Kind, Text: n.Text})
	}
	return r, nil
}

// standupCommits lists the commits since the cutoff, newest first. A repo
// with no commit yet has none.
func standupCommits(root string, since time.Time) ([]standupCommit, error) {
	commits := []standupCommit{}
	if exec.Command("git", "-C", root, "rev-parse", "-q", "--verify", "HEAD").Run() != nil {
		return commits, nil
	}
	out, err := exec.Command("git", "-C", root, "log", "--since="+since.UTC().Format(time.RFC3339), "--format=%h%x00%cI%x00%s").Output()
	if err != nil {
		return nil, fmt.Errorf("standup: git log in %s: %w", root, err)
	}
	for l := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if p := strings.SplitN(l, "\x00", 3); len(p) == 3 {
			commits = append(commits, standupCommit{Hash: p[0], Date: p[1], Subject: p[2]})
		}
	}
	return commits, nil
}

// standupTasks lists the unchecked items of every odd/tasks file, by file name.
func standupTasks(root string) []standupTask {
	tasks := []standupTask{}
	files, _ := filepath.Glob(filepath.Join(root, "odd", "tasks", "*.md"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, it := range corerun.Items(string(b)) {
			if !it.Done {
				tasks = append(tasks, standupTask{File: filepath.Base(f), ID: it.ID, Text: it.Text})
			}
		}
	}
	return tasks
}
