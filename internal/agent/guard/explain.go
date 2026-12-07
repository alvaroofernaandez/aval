package guard

// Explanation is why a command is, or is not, stopped.
type Explanation struct {
	Rule, Level, Layer string
	// Allowed is true when the allow-list names the command, so Rule is the one it skips.
	Allowed bool
}

// Explain runs the rules and the policy layers over cmd as the hook would,
// from the directory cwd. ok is false when no rule matches.
func Explain(cmd, cwd string, o RunOptions) (Explanation, bool) {
	ctx, pl := newContext(cwd, o)
	d := Decide(cmd, Options{Ctx: ctx, ReadAllow: readAllow(o)})
	rule, allowed := d.Rule, !d.Deny && !d.Ask
	if allowed {
		// The allow-list let it pass: name the rule it skipped.
		f, hit := Check(cmd, ctx)
		if !hit {
			return Explanation{}, false
		}
		rule = f.Rule
	}
	level := pl.get().level(rule)
	if d.Ask {
		level = LevelAsk
	} else if d.Deny {
		level = LevelDeny
	}
	return Explanation{Rule: rule, Level: level, Layer: pl.get().layer(rule), Allowed: allowed}, true
}

// RuleLevel is one rule's effective level and the layer that set it:
// built-in, global or project.
type RuleLevel struct{ Rule, Level, Layer string }

// Levels is every rule's effective level from the directory cwd, read as the
// hook reads the policy layers. It only reads.
func Levels(cwd string, o RunOptions) []RuleLevel {
	e := (&policyLoader{o: o, cwd: cwd}).get()
	out := make([]RuleLevel, 0, len(ruleText))
	for _, r := range Rules() {
		out = append(out, RuleLevel{r, e.level(r), e.layer(r)})
	}
	return out
}
