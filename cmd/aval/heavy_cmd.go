package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/devops/heavy"
)

const heavyUsage = "usage: aval heavy run [--] <command...> | status | watch [--once] [--dry-run] | install"

// runHeavy is `aval heavy ...`: the machine-wide queue for builds and test
// suites, and the watchdog launchd keeps running.
func runHeavy(args []string, c cmdIO) error {
	state, ok := avalStateDir(c.env)
	if !ok {
		return errors.New("heavy: no state directory: set HOME or XDG_STATE_HOME")
	}
	lock, last := filepath.Join(state, "heavy.lock"), filepath.Join(state, "heavy.last")
	if len(args) == 0 {
		return newUsage(heavyUsage)
	}
	switch verb, rest := args[0], args[1:]; verb {
	case "run":
		return heavyRun(rest, lock, last, c)
	case "status":
		if len(rest) == 0 {
			return heavyStatus(lock, last, c)
		}
	case "watch":
		return heavyWatch(rest, last, c)
	case "install":
		if len(rest) == 0 {
			return heavyInstall(state, c)
		}
	}
	return newUsage(heavyUsage)
}

func heavyRun(argv []string, lock, last string, c cmdIO) error {
	if len(argv) > 0 && argv[0] == "--" {
		argv = argv[1:]
	}
	if len(argv) == 0 {
		return newUsage(heavyUsage)
	}
	code, err := heavy.Run(heavy.RunOptions{Argv: argv, Env: os.Environ(), Lock: lock, Last: last, Stdout: c.stdout, Stderr: c.stderr})
	if err == nil && code != 0 {
		err = exitCode(code)
	}
	return err
}

func heavyWatch(args []string, last string, c cmdIO) error {
	fs := newFlagSet("heavy watch", c.stderr)
	once := fs.Bool("once", false, "look once and return")
	dry := fs.Bool("dry-run", false, "say what would be ended")
	if err := fs.Parse(args); err != nil {
		return err
	}
	memory, err := heavy.Memory()
	if err != nil {
		return err
	}
	w := heavy.Watcher{Limits: heavy.DefaultLimits(memory), Dry: *dry, Last: last, Log: c.stdout}
	if *once {
		_, err := w.Tick()
		return err
	}
	w.Watch()
	return nil
}

func heavyInstall(state string, c cmdIO) error {
	if _, err := heavy.Memory(); err != nil {
		return err
	}
	home, err := userHomeDir(c.env)
	if err != nil {
		return err
	}
	run := func(name string, a ...string) error { return exec.Command(name, a...).Run() }
	log := filepath.Join(state, "heavy-watch.log")
	if err := heavy.Install(home, filepath.Join(home, ".local", "bin", "aval"), log, os.Getuid(), run, time.Sleep); err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.stdout, "memory watchdog running (%s), log: %s\n", heavy.AgentLabel, log)
	return err
}

func heavyStatus(lock, last string, c cmdIO) error {
	queue := "free"
	if h, busy := heavy.Holder(lock); busy {
		queue = h
	}
	fmt.Fprintf(c.stdout, "queue:      %s\n", queue)
	free, err := heavy.FreePercent()
	if err != nil {
		return err
	}
	memory, err := heavy.Memory()
	if err != nil {
		return err
	}
	raw, err := heavy.PS()
	if err != nil {
		return err
	}
	var used uint64
	for _, t := range heavy.Trees(heavy.ParsePS(raw)) {
		used += t.RSS
	}
	const gb = 1 << 30
	l := heavy.DefaultLimits(memory)
	fmt.Fprintf(c.stdout, "memory:     %d%% available (limit %d%%)\n", free, l.MinFree)
	fmt.Fprintf(c.stdout, "heavy jobs: %.1f GB (limit %.1f GB)\n", float64(used)/gb, float64(l.MaxRSS)/gb)
	watchdog := "not installed: aval heavy install"
	if home, err := userHomeDir(c.env); err == nil && exists(heavy.AgentPath(home)) {
		watchdog = "installed"
	}
	fmt.Fprintf(c.stdout, "watchdog:   %s\n", watchdog)
	if b, err := os.ReadFile(last); err == nil {
		fmt.Fprintf(c.stdout, "last ended: %s\n", strings.TrimSpace(string(b)))
	}
	return nil
}
