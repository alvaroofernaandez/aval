package guard

import (
	"slices"
	"strings"
)

// --- heavy jobs --------------------------------------------------------

const ruleHeavy = "heavy-job"

// queueEnv marks, in the environment peel returns, a command that
// `aval heavy run` runs. No shell assignment can have this name, so a command
// cannot claim to be in the queue.
const queueEnv = "aval heavy run"

// queued strips `aval heavy run [--]`, so the rules read the command inside.
func queued(words []string) ([]string, bool) {
	if len(words) < 3 || base(words[0]) != "aval" || words[1] != "heavy" || words[2] != "run" {
		return words, false
	}
	return skipFlags(words[3:], nil), true
}

var (
	jsValued    = set("-C", "--dir", "-F", "--filter", "--prefix", "--workspace", "--cwd")
	testValued  = set("-c", "--config", "--project", "-t", "--testNamePattern", "--maxWorkers", "-w", "--reporter", "--root", "--dir")
	gradleLight = set("tasks", "help", "dependencies", "properties", "projects", "clean")
)

// heavyTools says, per build or test tool, when its arguments make a job that
// must go through the queue.
var heavyTools map[string]func(args []string) bool

func init() { // a package runner looks its tool up in the same table
	oneBuild := func(args []string) bool { return firstOf(args, nil) == "build" }
	runner := func(args []string) bool { return heavyScript(positionals(args, jsValued), args) }
	container := func(args []string) bool {
		pos := positionals(args, set("--context", "-c", "-H", "-f", "--file", "-p", "--project-name", "--env-file"))
		if len(pos) > 1 && (pos[0] == "buildx" || pos[0] == "compose") {
			return pos[1] == "build" || pos[1] == "bake" || slices.Contains(args, "--build")
		}
		return len(pos) > 0 && pos[0] == "build"
	}
	gradle := func(args []string) bool {
		tasks := positionals(args, set("-p", "--project-dir", "-x", "--exclude-task"))
		return slices.ContainsFunc(tasks, func(t string) bool { return !gradleLight[t] })
	}
	suite := func(args []string) bool { return !namesFile(positionals(args, testValued)) }
	heavyTools = map[string]func([]string) bool{
		"pnpm": runner, "npm": runner, "yarn": runner, "bun": runner, "npx": runner, "bunx": runner, "pnpx": runner,
		"next": oneBuild, "nest": oneBuild, "vite": oneBuild, "astro": oneBuild, "webpack": oneBuild,
		"jest": suite, "vitest": suite,
		"gradle": gradle, "gradlew": gradle,
		"docker": container, "podman": container,
		"xcodebuild": func([]string) bool { return true },
		"playwright": func(args []string) bool { return firstOf(args, testValued) == "test" && suite(args) },
		"turbo": func(args []string) bool {
			pos := positionals(args, set("--filter", "-F", "--concurrency", "--cwd"))
			return slices.ContainsFunc(pos, buildsOrTests) && !slices.Contains(pos, "dev")
		},
		"cargo": func(args []string) bool {
			return slices.Contains([]string{"build", "test", "nextest", "clippy"}, firstOf(args, set("-C", "--manifest-path")))
		},
		"go": func(args []string) bool {
			return slices.Contains([]string{"test", "build", "vet"}, firstOf(args, set("-C"))) && slices.Contains(args, "./...")
		},
		"rtk": func(args []string) bool { // it runs the command that follows
			if len(args) > 0 && slices.Contains([]string{"proxy", "test", "err"}, args[0]) {
				args = args[1:]
			}
			return len(args) > 0 && heavyJob(base(args[0]), args[1:])
		},
	}
}

// heavyJob reports a full test suite, a build or a Gradle task: what must go
// through `aval heavy run`. One test file passes, and so does a dev server,
// which would hold the queue for ever.
func heavyJob(name string, args []string) bool {
	heavy, ok := heavyTools[name]
	return ok && heavy(args)
}

func firstOf(args []string, valued map[string]bool) string {
	return append(positionals(args, valued), "")[0]
}

// heavyScript reads what a JavaScript package runner starts: a tool, or a
// package script named like a build or a test.
func heavyScript(pos, args []string) bool {
	if len(pos) > 1 && slices.Contains([]string{"run", "run-script", "exec", "dlx", "x"}, pos[0]) {
		pos = pos[1:]
	}
	if len(pos) == 0 {
		return false
	}
	if i := slices.Index(args, pos[0]); !buildsOrTests(pos[0]) {
		return heavyJob(base(pos[0]), args[i+1:])
	}
	return !namesFile(pos[1:])
}

func buildsOrTests(script string) bool {
	script = script[strings.LastIndexByte(script, '#')+1:] // turbo's package#task
	kind, rest, _ := strings.Cut(script, ":")
	return slices.Contains([]string{"test", "build", "verify", "typecheck", "e2e"}, kind) && rest != "watch"
}

func namesFile(pos []string) bool {
	return slices.ContainsFunc(pos, func(p string) bool {
		return strings.Contains(p, "/") || strings.Contains(p, ".test.") || strings.Contains(p, ".spec.")
	})
}

// inTerminal is the command `hc run [options] -- <command>` starts in a Herdr
// terminal, for the heavy rule alone: it returns a context that skips the rest.
func inTerminal(words []string, c Context) ([]string, Context, bool) {
	i := slices.Index(words, "--")
	if c.Heavy == nil || i < 0 || base(words[0]) != "hc" || words[1] != "run" {
		return nil, c, false
	}
	outer := c
	c.Level = func(rule string) string {
		if rule != ruleHeavy || outer.skip(rule) {
			return LevelAllow
		}
		return LevelDeny
	}
	return words[i+1:], c, true
}
