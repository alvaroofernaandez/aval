// Package rulesgen renders the relay rules block of each runtime from one
// template and keeps it in that runtime's rules file between markers. The
// block is sized by the tier the runtime is delivered at: none at T0, two
// lines at T1 and T2, the full protocol at T3, a pointer at T4.
package rulesgen

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

const (
	begin = "<!-- aval:relay:begin -->"
	end   = "<!-- aval:relay:end -->"
	// TemplatePath is the template, relative to the repository.
	TemplatePath = "config/shared/relay-rules.tmpl"
)

// ErrMarkers is a rules file whose relay markers do not pair up.
var ErrMarkers = errors.New("rulesgen: unpaired relay markers")

// Runtime is one rules target: where the runtime reads its rules and the
// tier its relay is delivered at. #68, #69 and #70 add rows.
type Runtime struct {
	Name string
	Path string // relative to the repository
	Tier relay.Tier
}

// Runtimes is the table of rules targets.
var Runtimes = []Runtime{
	// OpenCode loads MCP servers and AGENTS.md, and has no hook that replaces
	// its context: the cooperative relay.
	{Name: "opencode", Path: "config/opencode/AGENTS.md", Tier: relay.T3},
}

// Block renders the relay rules for tier from tmpl, without markers.
func Block(tmpl string, tier relay.Tier) (string, error) {
	t, err := template.New("relay-rules").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, struct{ Tier string }{tier.String()}); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()), nil
}

// Sync writes every runtime's block (or only reports the drift with check) and
// returns the paths whose block differs from the template. Text outside the
// markers is never touched.
func Sync(repo string, check bool) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(TemplatePath)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // a repository without the template manages no relay block
	}
	if err != nil {
		return nil, err
	}
	var drift []string
	for _, rt := range Runtimes {
		block, err := Block(string(raw), rt.Tier)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rt.Name, err)
		}
		path := filepath.Join(repo, filepath.FromSlash(rt.Path))
		doc, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		next, err := place(string(doc), block)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rt.Path, err)
		}
		if next == string(doc) {
			continue
		}
		drift = append(drift, rt.Path)
		if !check {
			if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
				return nil, err
			}
		}
	}
	return drift, nil
}

// place puts block between the markers of doc, appends the marked block when
// doc has none, and drops the markers when block is empty.
func place(doc, block string) (string, error) {
	i, j := strings.Index(doc, begin), strings.Index(doc, end)
	if (i < 0) != (j < 0) || j < i {
		return "", ErrMarkers
	}
	marked := begin + "\n" + block + "\n" + end + "\n"
	switch {
	case i < 0 && block == "":
		return doc, nil
	case i < 0:
		if !strings.HasSuffix(doc, "\n") {
			doc += "\n"
		}
		return doc + "\n" + marked, nil
	case block == "":
		return strings.TrimRight(doc[:i], "\n") + "\n" + strings.TrimLeft(doc[j+len(end):], "\n"), nil
	}
	return doc[:i] + marked + strings.TrimPrefix(doc[j+len(end):], "\n"), nil
}
