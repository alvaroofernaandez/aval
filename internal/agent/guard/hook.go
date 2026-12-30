package guard

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
)

// RunOptions is the machine a hook run needs, all injectable.
type RunOptions struct {
	Home     string
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
	// Exists reports whether a path exists (a stat, never an exec). Nil means
	// no project policy is looked for.
	Exists func(string) bool
	// HeavyAgent is the LaunchAgent of the memory watchdog. Heavy jobs must use
	// the queue only while it exists; empty means never.
	HeavyAgent string
	// WriteFile stores the last denied command (see recordDeny). Nil records nothing.
	WriteFile func(path string, data []byte) error
}

// AllowPath is where the allow-list lives: $AVAL_PRIVATE_DIR/guard.allow, else
// ~/.config/aval/private/guard.allow (the private overlay, outside the repo).
func AllowPath(getenv func(string) string, home string) string {
	if d := getenv("AVAL_PRIVATE_DIR"); d != "" {
		return filepath.Join(d, "guard.allow")
	}
	return filepath.Join(home, ".config", "aval", "private", "guard.allow")
}

// readAllow returns the entries of the allow-list; a missing file has none.
func readAllow(o RunOptions) func() ([]string, error) {
	return func() ([]string, error) {
		b, err := o.ReadFile(AllowPath(o.Getenv, o.Home))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return parseAllow(string(b)), nil
	}
}

// tmpRoots is the resolved $TMPDIR, the one temp root the fixed list cannot know.
func tmpRoots(o RunOptions) []string {
	if d := strings.ReplaceAll(o.Getenv("TMPDIR"), `\`, "/"); isAbs(d) {
		return []string{clean(d)}
	}
	return nil
}

// realPath resolves symlinks of p through its deepest existing ancestor, so a
// path that does not exist yet still resolves. Any failure returns p as is.
func realPath(p string) string {
	p = filepath.FromSlash(p)
	for rest := ""; ; {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.ToSlash(filepath.Join(r, rest))
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.ToSlash(filepath.Join(p, rest))
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
}

// newContext is the rule context of one hook run, with the policy it loads.
func newContext(cwd string, o RunOptions) (Context, *policyLoader) {
	pl := &policyLoader{o: o, cwd: cwd}
	return Context{Cwd: cwd, Home: o.Home, Tmp: tmpRoots(o), Real: realPath,
		Level:     func(rule string) string { return pl.get().level(rule) },
		Heavy:     func() bool { return o.HeavyAgent != "" && o.Exists != nil && o.Exists(o.HeavyAgent) },
		Protected: func(abs string) bool { return pl.get().paths.protects(abs) },
	}, pl
}

// Run reads a PreToolUse payload and writes a deny (or an ask, when the policy
// says so) when a Bash command breaks a rule. Anything unexpected, a panic included, writes nothing.
func Run(in io.Reader, out io.Writer, o RunOptions) {
	defer func() { _ = recover() }()
	raw, err := io.ReadAll(in)
	if err != nil {
		return
	}
	var p struct {
		Cwd       string `json:"cwd"`
		Agent     string `json:"agent"`           // set by the OpenCode plugin
		HookEvent string `json:"hook_event_name"` // sent by Claude Code only
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if json.Unmarshal(raw, &p) != nil || p.ToolName != "Bash" || p.ToolInput.Command == "" {
		return
	}
	ctx, pl := newContext(p.Cwd, o)
	d := Decide(p.ToolInput.Command, Options{Ctx: ctx, ReadAllow: readAllow(o), Note: pl.note})
	decision := "deny"
	switch {
	case d.Deny:
	case d.Ask:
		decision = "ask"
	default:
		return
	}
	if d.Deny {
		agent := "" // only known runtimes, so the docs can name them all
		switch {
		case p.Agent == "opencode":
			agent = p.Agent
		case p.Agent == "" && p.HookEvent != "":
			agent = "claude"
		}
		recordDeny(o, d.Rule, p.ToolInput.Command, agent, p.Cwd)
	}
	type specific struct {
		HookEventName            string `json:"hookEventName"`
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(struct {
		HookSpecificOutput specific `json:"hookSpecificOutput"`
	}{specific{"PreToolUse", decision, d.Reason}})
}
