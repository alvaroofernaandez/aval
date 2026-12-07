package guard

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// Levels a rule can have. The built-in level of every rule is deny.
const (
	LevelDeny  = "deny"
	LevelAsk   = "ask"
	LevelAllow = "allow"
)

// ErrPolicy marks a policy file that cannot be used.
var ErrPolicy = errors.New("invalid guard policy")

const (
	policyFile   = "guard.policy"
	projectDir   = ".aval"
	maxRepoDepth = 64
)

var levelRank = map[string]int{LevelAllow: 0, LevelAsk: 1, LevelDeny: 2}

// Policy is one parsed policy file: a level per rule id.
type Policy struct {
	Levels map[string]string
}

// ParsePolicy reads the policy format, one directive per line, `#` comments:
//
//	level RULE deny|ask|allow
//
// Any other line is an error.
func ParsePolicy(s string) (Policy, error) {
	p := Policy{Levels: map[string]string{}}
	for i, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		bad := func(why string) (Policy, error) { return Policy{}, fmt.Errorf("%w: line %d: %s", ErrPolicy, i+1, why) }
		if f[0] != "level" || len(f) != 3 {
			return bad("unknown directive " + f[0])
		}
		if _, ok := ruleText[f[1]]; !ok {
			return bad("unknown rule " + f[1])
		}
		if _, ok := levelRank[f[2]]; !ok {
			return bad("unknown level " + f[2])
		}
		p.Levels[f[1]] = f[2]
	}
	return p, nil
}

// PolicyPath is the private global policy, next to guard.allow.
func PolicyPath(getenv func(string) string, home string) string {
	return filepath.Join(filepath.Dir(AllowPath(getenv, home)), policyFile)
}

// effective is the policy of one hook run: the layers merged, and what to say
// about a layer that was ignored.
type effective struct {
	levels map[string]string
	notes  []string
}

func (e effective) level(rule string) string {
	if l, ok := e.levels[rule]; ok {
		return l
	}
	return LevelDeny
}

// policyLoader reads the layers once, the first time a decision needs them.
type policyLoader struct {
	o    RunOptions
	cwd  string
	done bool
	eff  effective
}

func (l *policyLoader) get() effective {
	if !l.done {
		l.done = true
		l.eff = l.load()
	}
	return l.eff
}

// load merges base < global < project. A layer that cannot be read or parsed
// is skipped, never trusted: the layers below it stand and the reason says so.
func (l *policyLoader) load() effective {
	e := effective{levels: map[string]string{}}
	if p, ok := l.layer(&e, PolicyPath(l.o.Getenv, l.o.Home)); ok {
		for r, lv := range p.Levels {
			e.levels[r] = lv
		}
	}
	if root := l.repoRoot(); root != "" {
		if p, ok := l.layer(&e, filepath.Join(root, projectDir, policyFile)); ok {
			for r, lv := range p.Levels {
				if levelRank[lv] > levelRank[e.level(r)] { // a project policy only tightens
					e.levels[r] = lv
				}
			}
		}
	}
	return e
}

func (l *policyLoader) layer(e *effective, file string) (Policy, bool) {
	b, err := l.o.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Policy{}, false
	}
	if err != nil {
		e.notes = append(e.notes, file+" is unreadable")
		return Policy{}, false
	}
	p, err := ParsePolicy(string(b))
	if err != nil {
		e.notes = append(e.notes, file+" is invalid ("+strings.TrimPrefix(err.Error(), ErrPolicy.Error()+": ")+")")
		return Policy{}, false
	}
	return p, true
}

// repoRoot walks up from the payload's cwd to the folder holding .git, with
// stats only. "" when there is none.
func (l *policyLoader) repoRoot() string {
	if l.o.Exists == nil || l.cwd == "" {
		return ""
	}
	d := filepath.FromSlash(l.cwd)
	for i := 0; i < maxRepoDepth; i++ {
		if l.o.Exists(filepath.Join(d, ".git")) {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return ""
}

// note is appended to a reason when a policy layer was ignored.
func (l *policyLoader) note() string {
	n := l.get().notes
	if len(n) == 0 {
		return ""
	}
	return " Policy ignored: " + strings.Join(n, "; ") + "; the built-in level applies."
}
