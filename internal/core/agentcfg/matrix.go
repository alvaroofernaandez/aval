package agentcfg

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Documented is implemented by an adapter that explains its support: what was
// checked and what each capability loses. The matrix prints it.
type Documented interface {
	Doc() Doc
}

// Doc is the prose behind an adapter's Capabilities.
type Doc struct {
	// Checked says what the adapter was verified against, or that it is
	// unverified.
	Checked string
	// Notes explains a capability that is not Full, in one line.
	Notes map[Capability]string
}

// Capabilities in matrix order.
var matrixOrder = []Capability{CapRules, CapSkills, CapCommands, CapAgents, CapHooks, CapPermissions, CapMCP}

// MatrixRow is one runtime of the support matrix.
type MatrixRow struct {
	Adapter      string            `json:"adapter"`
	Checked      string            `json:"checked"`
	Capabilities map[string]string `json:"capabilities"`
	Notes        map[string]string `json:"notes,omitempty"`
}

// SupportMatrix is what every adapter supports, sorted by adapter name.
type SupportMatrix struct {
	Capabilities []string    `json:"capabilities"`
	Rows         []MatrixRow `json:"adapters"`
}

// Matrix reads the declared support of adapters. It renders nothing.
func Matrix(adapters []Adapter) SupportMatrix {
	m := SupportMatrix{}
	for _, c := range matrixOrder {
		m.Capabilities = append(m.Capabilities, string(c))
	}
	for _, a := range adapters {
		row := MatrixRow{Adapter: a.Name(), Checked: "undocumented", Capabilities: map[string]string{}}
		caps := a.Capabilities()
		for _, c := range matrixOrder {
			row.Capabilities[string(c)] = caps[c].String()
		}
		if d, ok := a.(Documented); ok {
			doc := d.Doc()
			row.Checked = doc.Checked
			for c, n := range doc.Notes {
				if row.Notes == nil {
					row.Notes = map[string]string{}
				}
				row.Notes[string(c)] = n
			}
		}
		m.Rows = append(m.Rows, row)
	}
	sort.Slice(m.Rows, func(i, j int) bool { return m.Rows[i].Adapter < m.Rows[j].Adapter })
	return m
}

// JSON is the stable machine form: sorted keys, indented, a trailing newline.
func (m SupportMatrix) JSON() ([]byte, error) {
	b, err := json.MarshalIndent(m, "", "  ")
	return append(b, '\n'), err
}

// Table is the plain-text table `aval agents matrix` prints.
func (m SupportMatrix) Table() string {
	w := len("adapter")
	for _, r := range m.Rows {
		w = max(w, len(r.Adapter))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%-*s", w, "adapter")
	for _, c := range m.Capabilities {
		fmt.Fprintf(&b, "  %-11s", c)
	}
	b.WriteString("\n")
	for _, r := range m.Rows {
		fmt.Fprintf(&b, "%-*s", w, r.Adapter)
		for _, c := range m.Capabilities {
			fmt.Fprintf(&b, "  %-11s", r.Capabilities[c])
		}
		b.WriteString("\n")
	}
	return trimLines(b.String())
}

func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// Markdown is the generated docs/agents-matrix.md body.
func (m SupportMatrix) Markdown() string {
	var b strings.Builder
	b.WriteString("| adapter | " + strings.Join(m.Capabilities, " | ") + " |\n")
	b.WriteString("| --- |" + strings.Repeat(" --- |", len(m.Capabilities)) + "\n")
	for _, r := range m.Rows {
		b.WriteString("| " + r.Adapter)
		for _, c := range m.Capabilities {
			b.WriteString(" | " + r.Capabilities[c])
		}
		b.WriteString(" |\n")
	}
	for _, r := range m.Rows {
		fmt.Fprintf(&b, "\n### %s\n\nChecked: %s\n", r.Adapter, r.Checked)
		var keys []string
		for c := range r.Notes {
			keys = append(keys, c)
		}
		sort.Strings(keys)
		if len(keys) > 0 {
			b.WriteString("\n")
		}
		for _, c := range keys {
			fmt.Fprintf(&b, "- %s: %s\n", c, r.Notes[c])
		}
	}
	return b.String()
}
