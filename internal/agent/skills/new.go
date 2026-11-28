package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// ErrInvalidName is a name that is not lowercase words and digits joined by hyphens.
	ErrInvalidName = errors.New("invalid skill name")
	// ErrDuplicate is a name already used by another skill.
	ErrDuplicate = errors.New("skill already exists")
	// ErrLint is a SKILL.md that fails the lint.
	ErrLint = errors.New("skill fails the lint")
)

var validName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

const maxName = 64

const template = `---
name: %s
description: Use when <the situation that should load this skill>. Say what it does in one sentence.
---

# %s

Write the instructions here.
`

// New writes a skill template under dir/<name>/SKILL.md and lints it. existing
// are the names already taken in any scope. A rejected name leaves nothing on
// disk.
func New(dir, name string, existing []string) (string, error) {
	if len(name) > maxName || !validName.MatchString(name) {
		return "", fmt.Errorf("%w: %q must be lowercase words and digits joined by hyphens, at most %d characters", ErrInvalidName, name, maxName)
	}
	if slices.Contains(existing, name) {
		return "", fmt.Errorf("%w: %q is used by another skill", ErrDuplicate, name)
	}
	folder := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.Mkdir(folder, 0o755); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("%w: %s", ErrDuplicate, folder)
		}
		return "", err
	}
	path := filepath.Join(folder, "SKILL.md")
	if err := os.WriteFile(path, fmt.Appendf(nil, template, name, name), 0o644); err != nil {
		_ = os.RemoveAll(folder)
		return "", err
	}
	if err := Lint(path); err != nil {
		_ = os.RemoveAll(folder)
		return "", err
	}
	return path, nil
}

// Lint checks a SKILL.md: a name equal to its folder, and a description that
// says when to use the skill ("Use when" or "Trigger").
func Lint(path string) error {
	fm, ok := Frontmatter(path)
	if !ok {
		return fmt.Errorf("%w: %s has no frontmatter", ErrLint, path)
	}
	folder := filepath.Base(filepath.Dir(path))
	if fm["name"] != folder {
		return fmt.Errorf("%w: name %q is not the folder %q", ErrLint, fm["name"], folder)
	}
	desc := strings.ToLower(fm["description"])
	if desc == "" {
		return fmt.Errorf("%w: %s has no description", ErrLint, folder)
	}
	if !strings.Contains(desc, "use when") && !strings.Contains(desc, "trigger") {
		return fmt.Errorf("%w: the description of %s does not say when to use it (\"Use when ...\" or \"Trigger: ...\")", ErrLint, folder)
	}
	return nil
}
