package hookdialect

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

// Layout is the shape of a runtime's hook config file.
type Layout int

const (
	LayoutNone    Layout = iota // aval does not install hooks for this runtime
	LayoutNested                // {"hooks":{E:[{"hooks":[{"type","command"}]}]}}
	LayoutFlat                  // {"version":1,"hooks":{E:[{"command"}]}}
	LayoutCopilot               // {"version":1,"hooks":{E:[{"type","bash","powershell"}]}}, a file aval owns
	LayoutTOML                  // [[hooks]] tables in a marked block
)

// Config locates and shapes a runtime's hook config.
type Config struct {
	Dir     string // under the home directory; nothing is written unless it exists
	File    string // under Dir
	Layout  Layout
	Windows bool // the entry has its own Windows command field
	// Limit is the file under Dir that holds the early-trigger key; empty
	// when the runtime has none (EarlyTrigger is false).
	Limit string
}

func init() {
	for name, c := range map[string]Config{
		"codex":    {Dir: ".codex", File: "hooks.json", Layout: LayoutNested, Windows: true, Limit: "config.toml"},
		"qwen":     {Dir: ".qwen", File: "settings.json", Layout: LayoutNested},
		"gemini":   {Dir: ".gemini", File: "settings.json", Layout: LayoutNested},
		"cursor":   {Dir: ".cursor", File: "hooks.json", Layout: LayoutFlat},
		"windsurf": {Dir: ".codeium/windsurf", File: "hooks.json", Layout: LayoutFlat},
		"copilot":  {Dir: ".copilot", File: "hooks/aval-relay.json", Layout: LayoutCopilot, Windows: true},
		"kimi":     {Dir: ".kimi", File: "config.toml", Layout: LayoutTOML},
	} {
		d := All[name]
		d.Config = c
		All[name] = d
	}
}

// Markers of the TOML block.
const (
	tomlBegin = "# >>> aval relay >>>"
	tomlEnd   = "# <<< aval relay <<<"
)

// plain is the command on Windows (and the Windows field): the shell wrapper
// of the Claude Code hooks needs a POSIX shell.
func plain(name, event string) string { return "aval hook relay " + name + " " + event }

// posix finds the binary the way the Claude Code hooks do and never fails the
// runtime if it is missing.
func posix(name, event string) string {
	return `a="$HOME/.local/bin/aval"; [ -x "$a" ] || a="$(command -v aval)"; [ -x "$a" ] && "$a" hook relay ` + name + " " + event + " || true"
}

func (d Dialect) events() []string {
	var out []string
	for e := range d.Events {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// Installed reports whether data, the runtime's hook config, holds aval's
// relay entries: the relay is on for this runtime.
func (d Dialect) Installed(data []byte) bool {
	return bytes.Contains(data, []byte("hook relay "+d.Name+" "))
}

func (d Dialect) ours(cmd string) bool {
	return strings.Contains(cmd, "hook relay "+d.Name+" ")
}

// Merge returns data with the aval entries of d added, once. Entries that are
// not aval's are left as they are. goos picks the command for runtimes with
// no Windows field.
func (d Dialect) Merge(data []byte, goos string) ([]byte, error) {
	if d.Config.Layout == LayoutTOML {
		return d.mergeTOML(data), nil
	}
	stripped, err := d.Strip(data)
	if err != nil {
		return nil, err
	}
	root := map[string]any{}
	if len(stripped) > 0 {
		_ = json.Unmarshal(stripped, &root)
	}
	hooks, _ := root["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	for _, e := range d.events() {
		cmd := posix(d.Name, e)
		if goos == "windows" {
			cmd = plain(d.Name, e)
		}
		var entry map[string]any
		switch d.Config.Layout {
		case LayoutNested:
			h := map[string]any{"type": "command", "command": cmd}
			if d.Config.Windows {
				h["commandWindows"] = plain(d.Name, e)
			}
			entry = map[string]any{"hooks": []any{h}}
		case LayoutFlat:
			entry = map[string]any{"command": cmd}
		case LayoutCopilot:
			entry = map[string]any{"type": "command", "bash": posix(d.Name, e), "powershell": plain(d.Name, e)}
		}
		list, _ := hooks[e].([]any)
		hooks[e] = append(list, entry)
	}
	root["hooks"] = hooks
	if d.Config.Layout != LayoutNested {
		root["version"] = 1
	}
	return marshal(root)
}

func marshal(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Strip returns data without the aval entries of d, or nil when nothing else
// is left, so the caller can delete a file aval created.
func (d Dialect) Strip(data []byte) ([]byte, error) {
	if d.Config.Layout == LayoutTOML {
		out := d.stripTOML(data)
		if len(bytes.TrimSpace(out)) == 0 {
			return nil, nil
		}
		return out, nil
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	root := map[string]any{}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	hooks, _ := root["hooks"].(map[string]any)
	for e, v := range hooks {
		list, _ := v.([]any)
		var keep []any
		for _, item := range list {
			if kept, ok := d.dropOurs(item); ok {
				keep = append(keep, kept)
			}
		}
		if len(keep) == 0 {
			delete(hooks, e)
		} else {
			hooks[e] = keep
		}
	}
	if len(hooks) == 0 {
		delete(root, "hooks")
	}
	delete(root, "version")
	if len(root) == 0 {
		return nil, nil
	}
	if _, has := root["hooks"]; has && d.Config.Layout != LayoutNested {
		root["version"] = 1
	}
	return marshal(root)
}

// dropOurs removes aval's commands from one hook entry; ok is false when
// nothing is left of it.
func (d Dialect) dropOurs(item any) (any, bool) {
	m, _ := item.(map[string]any)
	if m == nil {
		return item, true
	}
	for _, k := range []string{"command", "bash"} {
		if s, _ := m[k].(string); d.ours(s) {
			return nil, false
		}
	}
	inner, isList := m["hooks"].([]any)
	if !isList {
		return item, true
	}
	var keep []any
	for _, h := range inner {
		hm, _ := h.(map[string]any)
		if s, _ := hm["command"].(string); hm != nil && d.ours(s) {
			continue
		}
		keep = append(keep, h)
	}
	if len(keep) == 0 {
		return nil, false
	}
	m["hooks"] = keep
	return m, true
}

func (d Dialect) mergeTOML(data []byte) []byte {
	out := d.stripTOML(data)
	var b strings.Builder
	b.Write(out)
	if len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
		b.WriteString("\n")
	}
	b.WriteString(tomlBegin + "\n")
	for _, e := range d.events() {
		b.WriteString("[[hooks]]\nevent = \"" + e + "\"\ncommand = '" + posix(d.Name, e) + "'\n")
	}
	b.WriteString(tomlEnd + "\n")
	return []byte(b.String())
}

func (d Dialect) stripTOML(data []byte) []byte {
	s := string(data)
	i := strings.Index(s, tomlBegin)
	j := strings.Index(s, tomlEnd)
	if i < 0 || j < i {
		return data
	}
	return []byte(s[:i] + strings.TrimPrefix(s[j+len(tomlEnd):], "\n"))
}
