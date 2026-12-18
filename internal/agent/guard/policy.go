package guard

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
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

// DefaultLevel is the built-in level of a rule, before any policy file.
func DefaultLevel(rule string) string {
	if rule == ruleSecretsPush || rule == ruleSecretsProd {
		return LevelAsk
	}
	return LevelDeny
}

var levelRank = map[string]int{LevelAllow: 0, LevelAsk: 1, LevelDeny: 2}

// Policy is one parsed policy file: a level per rule id and extra protected
// paths for the secret-read rule.
type Policy struct {
	Levels map[string]string
	// Paths holds absolute paths (no wildcard in a directory part is needed)
	// or, with no slash, a pattern matched against a path's base name.
	Paths []string
}

// ParsePolicy reads the policy format, one directive per line, `#` comments:
//
//	level RULE deny|ask|allow
//	protect GLOB
//
// A GLOB with no slash matches a base name (`*.pem`); `~/` is the home folder;
// any other needs root, the repo the file lives in, and is relative to it. A
// protected directory protects everything below it. Any other line is an error.
func ParsePolicy(s, home, root string) (Policy, error) {
	p := Policy{Levels: map[string]string{}}
	for i, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		bad := func(why string) (Policy, error) { return Policy{}, fmt.Errorf("%w: line %d: %s", ErrPolicy, i+1, why) }
		switch {
		case f[0] == "level" && len(f) == 3:
			if _, ok := ruleText[f[1]]; !ok {
				return bad("unknown rule " + f[1])
			}
			if _, ok := levelRank[f[2]]; !ok {
				return bad("unknown level " + f[2])
			}
			p.Levels[f[1]] = f[2]
		case f[0] == "protect" && len(f) == 2:
			g, ok := protectPattern(f[1], home, root)
			if !ok {
				return bad("cannot use path " + f[1])
			}
			p.Paths = append(p.Paths, g)
		default:
			return bad("unknown directive " + f[0])
		}
	}
	return p, nil
}

func protectPattern(g, home, root string) (string, bool) {
	g = strings.TrimSuffix(strings.ReplaceAll(g, `\`, "/"), "/")
	if _, err := path.Match(g, ""); err != nil || g == "" {
		return "", false
	}
	switch {
	case !strings.Contains(g, "/"):
		return g, true
	case g == "~" || strings.HasPrefix(g, "~/"):
		return clean(home + g[1:]), home != ""
	case isAbs(g):
		return clean(g), true
	}
	return clean(root + "/" + strings.TrimPrefix(g, "./")), root != ""
}

// protects reports whether abs, or a folder above it, matches a protected path.
func (p Policy) protects(abs string) bool {
	for q := abs; q != "" && q != "/" && q != "."; q = path.Dir(q) {
		for _, g := range p.Paths {
			name := q
			if !strings.Contains(g, "/") {
				name = path.Base(q)
			}
			if ok, _ := path.Match(g, name); ok {
				return true
			}
		}
	}
	return false
}

// PolicyPath is the private global policy, next to guard.allow.
func PolicyPath(getenv func(string) string, home string) string {
	return filepath.Join(filepath.Dir(AllowPath(getenv, home)), policyFile)
}

// effective is the policy of one hook run: the layers merged, and what to say
// about a layer that was ignored.
type effective struct {
	levels map[string]string
	layers map[string]string // the layer that set each level in levels
	paths  Policy
	global map[string]string // the levels of the global layer alone
	// protect is paths.Paths with the layer of each, for Status.
	protect []Protected
	notes   []string
}

func (e effective) level(rule string) string {
	if l, ok := e.levels[rule]; ok {
		return l
	}
	return DefaultLevel(rule)
}

// layer names where the level of rule comes from.
func (e effective) layer(rule string) string {
	if l, ok := e.layers[rule]; ok {
		return l
	}
	return "built-in"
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
	e := effective{levels: map[string]string{}, layers: map[string]string{}}
	g := PolicyPath(l.o.Getenv, l.o.Home)
	if p, ok := l.layer(&e, g, ""); ok {
		for r, lv := range p.Levels {
			e.levels[r], e.layers[r] = lv, "global"
		}
		e.global = p.Levels
		e.addPaths(p.Paths, "global")
	}
	if root := l.repoRoot(); root != "" {
		if p, ok := l.layer(&e, filepath.Join(root, projectDir, policyFile), root); ok {
			for r, lv := range p.Levels {
				if levelRank[lv] > levelRank[e.level(r)] { // a project policy only tightens
					e.levels[r], e.layers[r] = lv, "project"
				}
			}
			e.addPaths(p.Paths, "project")
		}
	}
	return e
}

func (e *effective) addPaths(paths []string, layer string) {
	e.paths.Paths = append(e.paths.Paths, paths...)
	for _, g := range paths {
		e.protect = append(e.protect, Protected{g, layer})
	}
}

func (l *policyLoader) layer(e *effective, file, root string) (Policy, bool) {
	b, err := l.o.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Policy{}, false
	}
	if err != nil {
		e.notes = append(e.notes, file+" is unreadable")
		return Policy{}, false
	}
	p, err := ParsePolicy(string(b), l.o.Home, filepath.ToSlash(root))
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
