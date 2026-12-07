package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jobs"
)

const jobUsage = "usage: aval job run [--] <command...> | attach|status|tail|kill <id> | list [--json]"

// jobAttachPoll is how often attach looks for new output.
const jobAttachPoll = 250 * time.Millisecond

// jobManager is the jobs under aval's state directory. Its supervisor is this
// same binary, started as `aval job supervise <id>` (not in the usage: it is
// the body of the detached process).
func jobManager(getenv func(string) string) (jobs.Manager, error) {
	dir, ok := avalStateDir(getenv)
	if !ok {
		return jobs.Manager{}, errors.New("job: no state directory: set HOME or XDG_STATE_HOME")
	}
	exe, err := os.Executable()
	if err != nil {
		return jobs.Manager{}, err
	}
	return jobs.Manager{Dir: filepath.Join(dir, "jobs"), Supervisor: []string{exe, "job", "supervise"}}, nil
}

// runJob runs `aval job <sub>`.
func runJob(sub []string, _ uiFlags, c cmdIO) error {
	if len(sub) == 0 {
		return newUsage(jobUsage)
	}
	m, err := jobManager(c.env)
	if err != nil {
		return err
	}
	verb, args := sub[0], sub[1:]
	switch verb {
	case "run":
		return jobRun(m, args, c)
	case "supervise":
		if len(args) != 1 {
			return newUsage(jobUsage)
		}
		return m.Supervise(args[0])
	case "list":
		return jobList(m, args, c)
	case "status", "tail", "attach", "kill":
		if id, flags := jobArgs(args); id != "" {
			return jobOne(m, verb, id, flags, c)
		}
	}
	return newUsage(jobUsage)
}

// jobArgs splits `<id> [--json]` in either order.
func jobArgs(args []string) (id string, asJSON bool) {
	for _, a := range args {
		switch {
		case a == "--json":
			asJSON = true
		case id == "" && !strings.HasPrefix(a, "-"):
			id = a
		default:
			return "", false
		}
	}
	return id, asJSON
}

func jobRun(m jobs.Manager, args []string, c cmdIO) error {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	meta, err := m.Run(args, wd)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(c.stdout, meta.ID)
	return err
}

func jobList(m jobs.Manager, args []string, c cmdIO) error {
	if len(args) > 1 || (len(args) == 1 && args[0] != "--json") {
		return newUsage(jobUsage)
	}
	all, err := m.List()
	if err != nil {
		return err
	}
	if len(args) == 1 {
		if all == nil {
			all = []jobs.Status{}
		}
		return writeJSON(c.stdout, all)
	}
	for _, st := range all {
		if _, err := fmt.Fprintln(c.stdout, jobLine(st)); err != nil {
			return err
		}
	}
	return nil
}

func jobLine(st jobs.Status) string {
	state := st.Name
	if st.Exit != nil {
		state += fmt.Sprintf(" (exit %d)", *st.Exit)
	}
	return fmt.Sprintf("%s  %s  %s", st.ID, state, strings.Join(st.Argv, " "))
}

func jobOne(m jobs.Manager, verb, id string, asJSON bool, c cmdIO) error {
	switch verb {
	case "status":
		st, err := m.Status(id)
		if err != nil {
			return err
		}
		if asJSON {
			return writeJSON(c.stdout, st)
		}
		_, err = fmt.Fprintln(c.stdout, jobLine(st))
		return err
	case "tail":
		root, err := relayRoot()
		if err != nil {
			return err
		}
		out, err := m.Tail(id, relayChain(c.env, root))
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(c.stdout, out)
		return err
	case "kill":
		return m.Kill(id)
	}
	return jobAttach(m, id, c)
}

// jobAttach shows the job's output from its start and follows it until the
// job ends or the person interrupts: leaving never stops the job.
func jobAttach(m jobs.Manager, id string, c cmdIO) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	chain := fmt.Sprintf("attach-%d", os.Getpid())
	for tick := time.NewTicker(jobAttachPoll); ; {
		out, err := m.Tail(id, chain)
		if err != nil {
			return err
		}
		fmt.Fprint(c.stdout, out)
		st, err := m.Status(id)
		if err != nil {
			return err
		}
		if st.State != relay.JobRunning && out == "" {
			if st.Exit != nil && *st.Exit != 0 {
				return exitCode(*st.Exit)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
