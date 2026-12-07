package ui

import (
	"slices"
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
	if m, ok := msg.(chromeMsg); ok {
		s.c = m.c
	}
	return s, nil
}

func (s secretsView) keys() keyMap   { return nil }
func (s secretsView) busy() busyKind { return busyIdle }

func (s secretsView) view() view {
	return view{body: s.body, status: s.c.tr.T("secrets.status", nil)}
}

// state is an entry's state: pending (requested, no value yet), ok (the
// keychain lists its name), missing, or not listed when the keychain could
// not say.
func (s secretsView) state(e secrets.Entry) (StateKind, string) {
	tr := s.c.tr
	switch {
	case e.Pending != "":
		return StateWarn, tr.T("secrets.state.pending", i18n.Args{"why": e.Pending})
	case s.listErr != nil:
		return StateWarn, tr.T("secrets.state.not_listed", nil)
	case slices.Contains(s.names, e.Name):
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
		k, word := s.state(e)
		out = append(out, cell(e.Name)+t.State(k, c.fit(word, max(l.width-hubCursorW-nw-4, 1))))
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
	for _, r := range s.rules {
		out = append(out, cell(r.Rule)+t.Text.Render(c.pad(r.Level, lw))+"  "+t.Muted.Render(c.fit(r.Layer, max(l.width-hubCursorW-nw-lw-4, 1))))
	}
	if len(out) > h {
		out = out[:max(h, 0)]
	}
	return out
}
