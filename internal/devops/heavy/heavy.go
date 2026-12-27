// Package heavy keeps build and test jobs from exhausting the memory of a Mac
// that several agents share: a queue that runs one heavy job at a time, and a
// watchdog that ends the largest build or test process tree when memory runs
// low.
//
// On 2026-12-27 three agents took a 16 GB Mac down twice within 20 minutes.
// The jobs started inside scripts, so reading command text is not enough: the
// watchdog looks at the processes themselves.
package heavy

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Proc is one row of `ps -axo pid=,ppid=,rss=,command=`.
type Proc struct {
	PID, PPID int
	RSS       uint64 // bytes
	Cmd       string
}

// ParsePS parses `ps -axo pid=,ppid=,rss=,command=` output.
func ParsePS(out string) []Proc {
	var procs []Proc
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		kb, err3 := strconv.ParseUint(f[2], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		procs = append(procs, Proc{PID: pid, PPID: ppid, RSS: kb << 10, Cmd: strings.Join(f[3:], " ")})
	}
	return procs
}

var (
	// tools are the executables that only build or test.
	tools = map[string]bool{
		"turbo": true, "next-server": true, "vitest": true, "cargo": true, "rustc": true,
		"xcodebuild": true, "swift-build": true, "swift-frontend": true, "chrome-headless-shell": true,
	}
	// nodeTool matches the package that owns the script a JavaScript runtime runs.
	nodeTool = regexp.MustCompile(`/(jest|jest-cli|jest-worker|vitest|tinypool|turbo|next|webpack|webpack-cli|vite|rollup|astro|typescript|eslint|@nestjs/cli|@playwright/test)/|/\.bin/(jest|vitest|turbo|next|webpack|vite|rollup|astro|tsc|eslint|nest)$`)
	javaTool = regexp.MustCompile(`org\.gradle\.|GradleWrapperMain|kotlin\.daemon|KotlinCompileDaemon`)
	valued   = map[string]bool{"-r": true, "--require": true, "--import": true, "--loader": true, "--experimental-loader": true}
)

// isJob reports a build or test process. It reads the executable and the
// script it runs, never the rest of the line: an agent whose prompt says "run
// jest" is not a test run.
func isJob(cmd string) bool {
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return false
	}
	switch exe := path.Base(f[0]); exe {
	case "java":
		return javaTool.MatchString(cmd)
	case "go":
		return len(f) > 1 && (f[1] == "test" || f[1] == "build" || f[1] == "vet")
	case "node", "bun", "deno":
		return nodeTool.MatchString(script(f[1:])) || len(f) > 1 && f[1] == "(vitest"
	default:
		return tools[exe]
	}
}

func script(args []string) string {
	for i := 0; i < len(args); i++ {
		if valued[args[i]] {
			i++
		} else if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
	}
	return ""
}

// Tree is a build or test process with everything below it.
type Tree struct {
	Root Proc
	PIDs []int // the root first
	RSS  uint64
}

// Trees groups the build and test processes under their topmost one, heaviest
// first. What started that one (a shell, pnpm, an agent) is never part of it.
func Trees(procs []Proc) []Tree {
	byPID := make(map[int]Proc, len(procs))
	kids := map[int][]Proc{}
	for _, p := range procs {
		byPID[p.PID] = p
		kids[p.PPID] = append(kids[p.PPID], p)
	}
	underJob := func(p Proc) bool {
		for n := 0; n < len(procs); n++ {
			parent, ok := byPID[p.PPID]
			if !ok {
				return false
			}
			if isJob(parent.Cmd) {
				return true
			}
			p = parent
		}
		return false
	}
	var out []Tree
	for _, p := range procs {
		if !isJob(p.Cmd) || underJob(p) {
			continue
		}
		t := Tree{Root: p}
		for queue := []Proc{p}; len(queue) > 0; queue = queue[1:] {
			t.PIDs = append(t.PIDs, queue[0].PID)
			t.RSS += queue[0].RSS
			queue = append(queue, kids[queue[0].PID]...)
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].RSS > out[j].RSS })
	return out
}

// Limits say when the watchdog acts.
type Limits struct {
	MaxRSS  uint64 // all build and test trees together
	MinFree int    // percent of memory available
}

// DefaultLimits leaves most of the machine to everything else.
func DefaultLimits(memory uint64) Limits { return Limits{MaxRSS: memory / 5 * 2, MinFree: 20} }

// minTree: below this, ending a tree does not help a machine short of memory.
const minTree = 512 << 20

// Pick chooses the tree to end, and says why. free is the percent of memory
// available.
func Pick(trees []Tree, free int, l Limits) (t Tree, why string, ok bool) {
	var total uint64
	for _, t := range trees {
		total += t.RSS
	}
	switch {
	case len(trees) == 0 || trees[0].RSS < minTree:
		return Tree{}, "", false
	case total > l.MaxRSS:
		return trees[0], fmt.Sprintf("build and test processes use %s, limit %s", size(total), size(l.MaxRSS)), true
	case free < l.MinFree:
		return trees[0], fmt.Sprintf("%d%% of memory available, limit %d%%", free, l.MinFree), true
	}
	return Tree{}, "", false
}

func size(b uint64) string { return fmt.Sprintf("%.1f GB", float64(b)/(1<<30)) }
