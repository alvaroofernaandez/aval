package ui

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// Editing a guard level from the secrets view: ←→ pick a level for the rule
// under the cursor, enter asks, and only the confirm's action row writes the
// private global policy. A level the project policy set is locked (ADR 0012).

// projectPolicyShown is the project policy as the view names it.
const projectPolicyShown = ".aval/guard.policy"

var (
	secretsMoveKeys = keyMap{
		{keys: []string{"up", "k"}, action: actUp, label: labelUpDown, desc: i18n.Key("key.move")},
		{keys: []string{"down", "j"}, action: actDown, label: labelUpDown, desc: i18n.Key("key.move")},
	}
	secretsPickKeys = keyMap{
		{keys: []string{"left", "h"}, action: actPrev, label: labelLeftRight, desc: i18n.Key("key.change")},
		{keys: []string{"right", "l"}, action: actNext, label: labelLeftRight, desc: i18n.Key("key.change")},
	}
	secretsSaveKey = binding{keys: []string{"enter"}, action: actSave, label: "enter", desc: i18n.Key("key.save"), core: true}
)

// rule is the rule under the cursor; ok is false with no rules.
func (s secretsView) rule() (GuardRule, bool) {
	if s.cursor < 0 || s.cursor >= len(s.rules) {
		return GuardRule{}, false
	}
	return s.rules[s.cursor], true
}

// locked: a project level is the tightest layer, and only its file changes it.
func (s secretsView) locked() bool {
	r, ok := s.rule()
	return !ok || r.Layer == "project" || s.svc.SetGuardLevel == nil || len(s.svc.GuardLevels) == 0
}

// shown is the level the cursor rule shows: the picked one, else its own.
func (s secretsView) shown(i int) string {
	if i == s.cursor && s.pick != "" {
		return s.pick
	}
	return s.rules[i].Level
}

func (s secretsView) keys() keyMap {
	if s.asking {
		return s.conf.keys()
	}
	km := keyMap{}
	if len(s.rules) > 1 {
		km = append(km, secretsMoveKeys...)
	}
	if s.locked() {
		return km
	}
	km = append(km, secretsPickKeys...)
	if r, _ := s.rule(); s.pick != "" && s.pick != r.Level {
		km = append(km, secretsSaveKey)
	}
	return km
}

func (s secretsView) key(msg tea.KeyMsg) (screen, tea.Cmd) {
	if s.asking {
		return s.confirmKey(msg)
	}
	act, ok := s.keys().lookup(msg.String())
	if !ok {
		return s, nil
	}
	n := len(s.rules)
	switch act {
	case actUp, actDown:
		step := map[action]int{actUp: n - 1, actDown: 1}[act]
		s.cursor, s.pick = (s.cursor+step)%n, ""
	case actPrev, actNext:
		lv := s.svc.GuardLevels
		i := slices.Index(lv, s.shown(s.cursor))
		step := map[action]int{actPrev: len(lv) - 1, actNext: 1}[act]
		s.pick = lv[(max(i, 0)+step)%len(lv)]
	case actSave:
		return s.ask()
	}
	return s, nil
}

// ask opens the confirm on Cancel; its safety line is the command that undoes.
func (s secretsView) ask() (screen, tea.Cmd) {
	tr, r := s.c.tr, s.rules[s.cursor]
	conf, err := newConfirm(confirmDestructive, confirmSpec{
		Action:     tr.T("secrets.set.action", i18n.Args{"rule": r.Rule, "level": s.pick}),
		ActionNote: tr.T("secrets.set.note", nil),
		Safety:     tr.T("secrets.set.safety", i18n.Args{"rule": r.Rule, "level": r.Level}),
	})
	if err != nil {
		panic(err) // the spec above always has a safety line and an action
	}
	s.asking, s.conf = true, conf
	return s, nil
}

func (s secretsView) confirmKey(msg tea.KeyMsg) (screen, tea.Cmd) {
	var ch confirmChoice
	s.conf, ch = s.conf.update(msg)
	switch ch {
	case choiceCancel:
		s.asking = false
	case choiceAction:
		s.asking = false
		rule, level := s.rules[s.cursor].Rule, s.pick
		s.setErr = s.svc.SetGuardLevel(rule, level)
		s.setRule, s.setLevel, s.pick = rule, level, ""
		s.loadRules()
	}
	return s, nil
}

// editLines are what follows the rules: the confirm, the result of the last
// write, or why the cursor rule cannot change.
func (s secretsView) editLines(l layout) []string {
	c, t := s.c, s.c.theme
	switch {
	case s.asking:
		return append([]string{""}, s.conf.lines(c, l)...)
	case s.setErr != nil:
		return append([]string{""}, failureLines(c, l, c.tr.T("secrets.set.failed", i18n.Args{"rule": s.setRule}), s.setErr.Error(), "")...)
	case s.setRule != "":
		return []string{"", t.State(StateOK, c.fit(c.tr.T("secrets.set.done", i18n.Args{"rule": s.setRule, "level": s.setLevel}), max(l.width-2, 1)))}
	}
	if r, ok := s.rule(); ok && r.Layer == "project" {
		out := []string{""}
		for _, w := range c.wrap(c.tr.T("secrets.locked", i18n.Args{"rule": r.Rule, "what": projectPolicyShown}), l.width) {
			out = append(out, t.Muted.Render(w))
		}
		return out
	}
	return nil
}
