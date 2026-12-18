package guard

// Protected is one protect glob of a policy and the layer that holds it:
// global or project.
type Protected struct{ Glob, Layer string }

// State is what `aval guard` shows: every rule's level, the preset the global
// policy matches ("" for none), the protected paths and the allow-list.
type State struct {
	Rules     []RuleLevel
	Preset    string
	Protected []Protected
	Allowed   []string
}

// Status reads State from the directory cwd as the hook reads it. It only reads.
// An unreadable allow-list leaves Allowed empty.
func Status(cwd string, o RunOptions) State {
	e := (&policyLoader{o: o, cwd: cwd}).get()
	allowed, _ := readAllow(o)()
	rules := make([]RuleLevel, 0, len(ruleText))
	for _, r := range Rules() {
		rules = append(rules, RuleLevel{r, e.level(r), e.layer(r)})
	}
	return State{Rules: rules, Preset: e.preset(), Protected: e.protect, Allowed: allowed}
}

// preset is the preset whose levels the global layer sets for every rule.
func (e effective) preset() string {
	for _, name := range Presets() {
		levels, _ := PresetLevels(name)
		match := true
		for r, lv := range levels {
			if g, ok := e.global[r]; ok && g != lv || !ok && DefaultLevel(r) != lv {
				match = false
				break
			}
		}
		if match {
			return name
		}
	}
	return ""
}
