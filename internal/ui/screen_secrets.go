package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// The secrets view (issue #185): the secrets the project's
// .aval/secrets.manifest declares, each with its state, and the guard rules
// with their effective level. It reads when it opens, never at hub start, and
// only names: the keychain is reached through List, never Get, so no value
// is read or shown.

func init() { registerView(viewSecrets, func(svc Services) screen { return newSecretsView(svc) }) }

const (
	viewSecrets = "secrets"
	// manifestShown is the manifest as the view names it, in the project.
	manifestShown = ".aval/secrets.manifest"
)

type secretsView struct {
	svc Services
	c   chrome

	entries []secrets.Entry
	manErr  error
	// names are the keychain's names; listErr is why they could not be listed.
	names   []string
	listErr error
	rules   []GuardRule

	// cursor is the rule row; pick the level ←→ chose for it, "" for none.
	cursor int
	pick   string
	// asking is the confirm of a level change; setRule, setLevel and setErr
	// are the last write and how it went.
	asking            bool
	conf              confirm
	setRule, setLevel string
	setErr            error
}

func newSecretsView(svc Services) secretsView {
	s := secretsView{svc: svc, c: chrome{tr: svc.tr}}
	if svc.SecretsManifest != nil {
		s.entries, s.manErr = svc.SecretsManifest()
	}
	if svc.SecretNames != nil && len(s.entries) > 0 {
		s.names, s.listErr = svc.SecretNames()
	}
	s.loadRules()
	return s
}

func (s *secretsView) loadRules() {
	if s.svc.GuardRules != nil {
		s.rules = s.svc.GuardRules()
	}
}

func (s secretsView) init() tea.Cmd { return nil }

func (s secretsView) update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case chromeMsg:
		s.c = m.c
	case tea.KeyMsg:
		return s.key(m)
	}
	return s, nil
}

func (s secretsView) busy() busyKind { return busyIdle }

func (s secretsView) view() view {
	status := s.c.tr.T("secrets.status", nil)
	if s.asking {
		status = s.conf.status()
	}
	return view{body: s.body, status: status}
}

// state is an entry's state: pending (requested, no value yet), ok (the
// keychain lists its name), missing, or not listed when the keychain could
// not say.
func (s secretsView) state(e secrets.Entry) (StateKind, string) {
	tr := s.c.tr
	st := secrets.StateOf(e, s.names)
	switch {
	case st == secrets.StatePending:
		return StateWarn, tr.T("secrets.state.pending", i18n.Args{"why": e.Pending})
	case s.listErr != nil:
		return StateWarn, tr.T("secrets.state.not_listed", nil)
	case st == secrets.StateStored:
		return StateOK, tr.T("secrets.state.ok", nil)
	}
	return StateFail, tr.T("secrets.state.missing", nil)
}

// nameW is the name column: the longest secret or rule name, capped so a
// state still fits.
func (s secretsView) nameW(l layout) int {
	w := 0
	for _, e := range s.entries {
		w = max(w, lipgloss.Width(e.Name))
	}
	for _, r := range s.rules {
		w = max(w, lipgloss.Width(r.Rule))
	}
	return min(w, max(l.width/2-hubCursorW, 1))
}

func (s secretsView) body(l layout, h int) []string {
	c, t := s.c, s.c.theme
	out := c.headingRow(l, c.tr.T("secrets.title", nil), t.Heading, manifestShown, t.Muted)
	out = append(out, "")
	nw := s.nameW(l)
	cell := func(name string) string {
		return strings.Repeat(" ", hubCursorW) + t.Text.Render(c.pad(name, nw)) + "  "
	}
	switch {
	case s.manErr != nil:
		out = append(out, failureLines(c, l, c.tr.T("secrets.read_error", i18n.Args{"what": manifestShown}), s.manErr.Error(), "")...)
	case len(s.entries) == 0:
		for _, w := range c.wrap(c.tr.T("secrets.none", i18n.Args{"what": manifestShown}), l.width) {
			out = append(out, t.Text.Render(w))
		}
	}
	for _, e := range s.entries {
		// A `dev:` or `prod:` line is tagged with its environment, muted.
		k, word := s.state(e)
		tag := ""
		if e.Env != "" {
			tag = "  " + t.Muted.Render(e.Env)
		}
		out = append(out, cell(e.Name)+t.State(k, c.fit(word, max(l.width-hubCursorW-nw-4-lipgloss.Width(tag), 1)))+tag)
	}
	if s.listErr != nil {
		out = append(out, "")
		out = append(out, failureLines(c, l, c.tr.T("secrets.list_error", nil), s.listErr.Error(), "aval secrets list")...)
	}
	out = append(out, "")
	out = append(out, c.headingRow(l, c.tr.T("secrets.rules", nil), t.Heading, "", t.Muted)...)
	out = append(out, "")
	lw := 0
	for _, lv := range s.svc.GuardLevels {
		lw = max(lw, lipgloss.Width(lv))
	}
	for _, r := range s.rules {
		lw = max(lw, lipgloss.Width(r.Level))
	}
	at := len(out) + s.cursor
	for i, r := range s.rules {
		row := cell(r.Rule) + t.Text.Render(c.pad(s.shown(i), lw))
		if i == s.cursor {
			// The confirm below holds the cursor while it asks.
			marker := strings.Repeat(" ", hubCursorW)
			if !s.asking {
				marker = t.Marker.Render(c.pad(t.Glyphs.Cursor, hubCursorW))
			}
			row = marker + t.Selected.Render(c.pad(r.Rule, nw)) + "  " + t.Selected.Render(c.pad(s.shown(i), lw))
		}
		out = append(out, row+"  "+t.Muted.Render(c.fit(r.Layer, max(l.width-hubCursorW-nw-lw-4, 1))))
	}
	out = append(out, s.editLines(l)...)
	// Scroll to the end, as far as keeps the cursor rule in view.
	top := min(max(len(out)-h, 0), at)
	return out[top:min(top+max(h, 0), len(out))]
}
