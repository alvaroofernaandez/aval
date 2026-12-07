package lint

import (
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// avalCallRe finds `aval <command> [<word>]`, also through the `"$a"` variable
// the installed hooks use.
var avalCallRe = regexp.MustCompile(`(?:"\$a"|\baval)\s+([A-Za-z][\w-]*)(?:\s+([A-Za-z][\w-]*))?`)

type hookEntry struct {
	Command string `json:"command"`
}

type settingsFile struct {
	Hooks map[string][]struct {
		Hooks []hookEntry `json:"hooks"`
	} `json:"hooks"`
	StatusLine hookEntry `json:"statusLine"`
}

// commands lists every command the file runs, in a stable order.
func (s settingsFile) commands() []string {
	var out []string
	events := make([]string, 0, len(s.Hooks))
	for e := range s.Hooks {
		events = append(events, e)
	}
	slices.Sort(events)
	for _, e := range events {
		for _, group := range s.Hooks[e] {
			for _, h := range group.Hooks {
				out = append(out, h.Command)
			}
		}
	}
	if s.StatusLine.Command != "" {
		out = append(out, s.StatusLine.Command)
	}
	return out
}

// checkHooks: a hook or status line that calls aval must name a command and
// hook aval has, and one that runs a repo-relative script must find it. The
// names come from Options; if they are missing the rule says so, once.
func checkHooks(in Input) ([]Finding, int) {
	files := in.named("settings.json", "settings.local.json")
	var out []Finding
	noNames := false
	for _, p := range files {
		b, bad := in.read(p)
		if bad != nil {
			out = append(out, bad...)
			continue
		}
		var s settingsFile
		if err := json.Unmarshal(b, &s); err != nil {
			out = append(out, Finding{Path: p, Ref: "json", Message: "invalid settings JSON: " + err.Error()})
			continue
		}
		for _, cmd := range s.commands() {
			for _, m := range avalCallRe.FindAllStringSubmatch(cmd, -1) {
				if len(in.Opts.Commands) == 0 || len(in.Opts.Hooks) == 0 {
					if !noNames {
						noNames = true
						out = append(out, Finding{Path: p, Ref: "options", Message: "no aval command or hook names were given, so hook commands cannot be checked"})
					}
					continue
				}
				switch {
				case !slices.Contains(in.Opts.Commands, m[1]):
					out = append(out, Finding{Path: p, Ref: m[1], Message: "aval has no command " + m[1]})
				case m[1] == "hook" && m[2] != "" && !slices.Contains(in.Opts.Hooks, m[2]):
					out = append(out, Finding{Path: p, Ref: m[2], Message: "aval has no hook " + m[2]})
				}
			}
			if script := repoScript(cmd); script != "" {
				if _, err := fs.Stat(in.FS, script); err != nil {
					out = append(out, Finding{Path: p, Ref: "./" + script, Message: "hook runs ./" + script + ", which does not exist"})
				}
			}
		}
	}
	return out, len(files)
}

// repoScript returns the repo-relative path a command starts with ("./x.sh",
// "$CLAUDE_PROJECT_DIR/x.sh"), or "".
func repoScript(cmd string) string {
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return ""
	}
	t := strings.Trim(f[0], `"'`)
	for _, pre := range []string{"./", "$CLAUDE_PROJECT_DIR/", "${CLAUDE_PROJECT_DIR}/"} {
		if rest, ok := strings.CutPrefix(t, pre); ok {
			if c := path.Clean(rest); fs.ValidPath(c) && c != "." {
				return c
			}
		}
	}
	return ""
}
