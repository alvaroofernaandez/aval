package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/memory"
	"github.com/alvaroofernaandez/aval/internal/core/deps"
)

// cmdIO is what a command gets from the process: its streams and its
// environment. main passes the real ones; tests pass buffers and a map, so a
// command runs in process with nothing shared between two calls.
type cmdIO struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	env            func(string) string
	// prober finds the tools of the dependency inventory; nil is the real
	// machine, probed through env's PATH.
	prober deps.Prober
	// devcheck is the machine `aval dev check` runs on; nil is the real one.
	devcheck *devCheckEnv
	// shot is the machine `aval shot` runs on; nil is the real one.
	shot *shotDeps
	// memory is the store `aval memory` runs on; nil opens the one --store names.
	memory memory.Store
	// agent starts the ACP agent of `aval relay run`; nil spawns the process.
	agent func(argv []string, dir string, stderr io.Writer) (agentProc, error)
}

// exitCode is an error that ends run with exactly this code and prints
// nothing: tmux and `aval dev run` hand back the code of what they ran.
type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("exit status %d", int(c)) }

// runRepoScoped runs the standalone commands that take --repo.
func runRepoScoped(name string, sub []string, repoFlag string, ui uiFlags, c cmdIO) error {
	if name == "bugreport" {
		return runBugreport(sub, repoFlag, ui, c)
	}
	return runGenerations(sub, repoFlag, c)
}

// runStandalone runs the commands that need no repository and no update
// check: the skill tooling, dev and deps. handled is false for any other
// command, which dispatch then resolves as before.
func runStandalone(name string, sub []string, repoFlag string, ui uiFlags, c cmdIO) (handled bool, err error) {
	switch name {
	case "kiri":
		return true, runKiri(sub)
	case "docker":
		return true, runDocker(sub)
	case "pdf":
		return true, runPDF(sub, c.stdout)
	case "deck":
		return true, runDeck(sub, c.stdout, realDeckDeps())
	case "dev":
		return true, runDevSub(sub, repoFlag, ui, c)
	case "deps", "bench", "guard", "lint", "eval", "memory", "job", "agents", "init", "standup": // bench invokes the hooks in a temporary HOME: no repo, no config
		return true, map[string]func([]string, uiFlags, cmdIO) error{"deps": runDeps, "bench": runBench, "guard": runGuardPolicy, "lint": runLint, "eval": runEval, "memory": runMemoryFlags, "job": runJob, "agents": runAgents, "init": runInitCwd, "standup": runStandupFlags}[name](sub, ui, c)
	case "run":
		return true, runTask(sub, c)
	case "acp":
		return true, runAcp(sub, ui, c)
	case "relay":
		return true, runRelay(sub, ui, c)
	case "bugreport", "generations":
		return true, runRepoScoped(name, sub, repoFlag, ui, c)
	case "secrets":
		return true, runSecrets(sub, c, realSecretsDeps(ui.Lang))
	case "notes":
		wd, _ := os.Getwd()
		return true, runNotes(sub, repoRootOr(wd), time.Now(), c)
	case "context":
		wd, _ := os.Getwd()
		return true, runContext(sub, wd, c)
	case "usage", "insights", "history", "skills", "mcp", "shot", "ctl", "lesson", "heavy":
		return true, map[string]func([]string, cmdIO) error{"usage": runUsage, "insights": runInsights, "history": runHistory, "skills": runSkills, "mcp": runMCP, "shot": runShot, "ctl": runCtl, "lesson": runLessonReal, "heavy": runHeavy}[name](sub, c)
	}
	return false, nil
}
