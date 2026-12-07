package agentcfg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// JSON encodes v indented, without HTML escaping, ending with a newline: the
// shape every adapter writes its JSON files in.
func JSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("agentcfg: %w", err)
	}
	return buf.Bytes(), nil
}

// Warn reports an element the runtime cannot express, or only in part.
func (r *Rendered) Warn(id string, c Capability, reason string) {
	r.Warnings = append(r.Warnings, Warning{ID: id, Capability: c, Reason: reason})
}

// SkillFiles copies every skill directory of cfg, byte for byte, to
// <dir>/<name>/..., and marks each skill projected.
func SkillFiles(cfg Config, r *Rendered, dir string) ([]File, error) {
	var out []File
	for _, s := range cfg.Skills {
		for _, f := range s.Files {
			b, err := os.ReadFile(filepath.Join(s.Dir, filepath.FromSlash(f)))
			if err != nil {
				return nil, fmt.Errorf("agentcfg: skill %s: %w", s.Name, err)
			}
			out = append(out, File{Path: dir + "/" + s.Name + "/" + f, Data: b})
		}
		r.Projected = append(r.Projected, "skill."+s.Name)
	}
	return out, nil
}

// RulesText joins the rules of cfg into one markdown document and marks each
// rule projected.
func RulesText(cfg Config, r *Rendered) []byte {
	var b strings.Builder
	for i, rule := range cfg.Rules {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(strings.TrimSpace(rule.Body))
		r.Projected = append(r.Projected, "rule."+rule.ID)
	}
	b.WriteString("\n")
	return []byte(b.String())
}

// Allowed lists the MCP servers of m that are not denied, in model order.
func (m MCP) Allowed() []MCPServer {
	var out []MCPServer
	for _, s := range m.Servers {
		if !slices.Contains(m.Denied, s.Name) {
			out = append(out, s)
		}
	}
	return out
}

// LoseCapabilities warns of every element of a capability in reasons.
func (r *Rendered) LoseCapabilities(cfg Config, reasons map[Capability]string) {
	for _, e := range cfg.Elements() {
		if reason, ok := reasons[e.Capability]; ok {
			r.Warn(e.ID, e.Capability, reason)
		}
	}
}

// DroppedKeys lists the top-level front-matter keys of raw that are not in
// keep: what a runtime that reads only keep would ignore.
func DroppedKeys(raw string, keep ...string) []string {
	rest, ok := strings.CutPrefix(raw, "---\n")
	if !ok {
		return nil
	}
	head, _, _ := strings.Cut(rest, "\n---")
	var out []string
	for _, ln := range strings.Split(head, "\n") {
		if ln == "" || ln[0] == ' ' || ln[0] == '\t' || ln[0] == '-' {
			continue
		}
		k, _, _ := strings.Cut(ln, ":")
		if k = strings.TrimSpace(k); k != "" && !slices.Contains(keep, k) {
			out = append(out, k)
		}
	}
	return out
}

// YAMLScalar is s as a one-line YAML value: plain when that is safe, else a
// double-quoted string.
func YAMLScalar(s string) string {
	if s != "" && s == strings.TrimSpace(s) && !strings.ContainsAny(s, ":#{}[]&*!|>'\"%@`\n\r\t\\,") {
		return s
	}
	b, _ := json.Marshal(s)
	return string(b)
}

// TOMLKey is s as a TOML key: bare when it can be, else quoted.
func TOMLKey(s string) string {
	bare := s != ""
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			bare = false
		}
	}
	if bare {
		return s
	}
	return TOMLString(s)
}

// TOMLString is s as a TOML basic string.
func TOMLString(s string) string { return `"` + tomlEscape(s, false) + `"` }

// TOMLText is s as a TOML multi-line basic string ending in a newline.
func TOMLText(s string) string {
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return "\"\"\"\n" + tomlEscape(s, true) + "\"\"\""
}

func tomlEscape(s string, multiline bool) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '"':
			b.WriteString(`\"`)
		case r == '\n' && multiline, r == '\t':
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MCPOutcomes marks every server projected, or warned when denied, and every
// denied name projected (the adapter leaves it out of its files).
func MCPOutcomes(cfg Config, r *Rendered) {
	for _, s := range cfg.MCP.Servers {
		if slices.Contains(cfg.MCP.Denied, s.Name) {
			r.Warn("mcp."+s.Name, CapMCP, "denied, left out of the rendering")
			continue
		}
		r.Projected = append(r.Projected, "mcp."+s.Name)
	}
	for _, d := range cfg.MCP.Denied {
		r.Projected = append(r.Projected, "mcp.denied."+d)
	}
}
