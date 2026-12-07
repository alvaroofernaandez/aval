package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Runner runs engram with env added to the environment; it returns stdout.
type Runner func(ctx context.Context, env []string, args ...string) ([]byte, error)

// Engram is the adapter over the engram CLI (v3.7). Search returns the CLI
// previews (content cut near 300 characters); Export returns full records.
type Engram struct {
	run     Runner
	dataDir string
}

// NewEngram runs the real engram binary. dataDir becomes ENGRAM_DATA_DIR; empty
// is the default, real store, so tests must always give one.
func NewEngram(dataDir string) *Engram { return &Engram{run: execRunner, dataDir: dataDir} }

func execRunner(ctx context.Context, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "engram", args...)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("%w: engram is not on PATH", ErrUnavailable)
		}
		return nil, fmt.Errorf("%w: %v: %s", ErrBackend, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func (e *Engram) do(ctx context.Context, args ...string) ([]byte, error) {
	var env []string
	if e.dataDir != "" {
		env = []string{"ENGRAM_DATA_DIR=" + e.dataDir}
	}
	out, err := e.run(ctx, env, args...)
	if err != nil && !errors.Is(err, ErrUnavailable) && !errors.Is(err, ErrBackend) {
		err = fmt.Errorf("%w: %v", ErrBackend, err)
	}
	return out, err
}

// unknownProject: the CLI fails on a project without data; the port says empty.
func unknownProject(err error) bool {
	return err != nil && strings.Contains(err.Error(), "unknown project")
}

func projectArgs(project string) []string {
	if project == "" {
		return []string{"--all"}
	}
	return []string{"--project", project}
}

var savedID = regexp.MustCompile(`#(\d+)`)

func (e *Engram) Save(ctx context.Context, o Observation) (Observation, error) {
	if err := validate(o); err != nil {
		return Observation{}, err
	}
	o = withDefaults(o)
	args := []string{"save", o.Title, o.Content, "--type", o.Type, "--scope", o.Scope}
	if o.Project != "" {
		args = append(args, "--project", o.Project)
	}
	if o.TopicKey != "" {
		args = append(args, "--topic", o.TopicKey)
	}
	out, err := e.do(ctx, args...)
	if err != nil {
		return Observation{}, err
	}
	m := savedID.FindSubmatch(out)
	if m == nil {
		return Observation{}, fmt.Errorf("%w: no id in %q", ErrBackend, bytes.TrimSpace(out))
	}
	o.ID = string(m[1])
	return o, nil
}

func (e *Engram) Search(ctx context.Context, q Query) ([]Observation, error) {
	if strings.TrimSpace(q.Text) == "" {
		return nil, ErrEmpty
	}
	args := append([]string{"search", q.Text, "--match", "all"}, projectArgs(q.Project)...)
	if q.Type != "" {
		args = append(args, "--type", q.Type)
	}
	if q.Limit > 0 {
		args = append(args, "--limit", strconv.Itoa(q.Limit))
	}
	out, err := e.do(ctx, args...)
	if unknownProject(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseSearch(out), nil
}

var (
	searchHead = regexp.MustCompile(`^\[\d+\] #(\d+) \(([^)]*)\) — (.*)$`)
	searchMeta = regexp.MustCompile(`^\s+\S.* \| project: (.*) \| scope: (.*)$`)
)

// parseSearch reads `engram search` output: a header, the content, a meta line.
func parseSearch(out []byte) []Observation {
	var res []Observation
	var cur *Observation
	var body []string
	for _, line := range strings.Split(string(out), "\n") {
		if m := searchHead.FindStringSubmatch(line); m != nil {
			res = append(res, Observation{ID: m[1], Type: m[2], Title: m[3]})
			cur, body = &res[len(res)-1], nil
			continue
		}
		if cur == nil {
			continue
		}
		if m := searchMeta.FindStringSubmatch(line); m != nil {
			cur.Project, cur.Scope = m[1], m[2]
			cur.Content = strings.TrimPrefix(strings.Join(body, "\n"), "    ")
			cur = nil
			continue
		}
		body = append(body, line)
	}
	return res
}

func (e *Engram) Context(ctx context.Context, project string) (string, error) {
	out, err := e.do(ctx, append([]string{"context"}, projectArgs(project)...)...)
	if unknownProject(err) {
		return "", nil
	}
	return strings.TrimSpace(string(out)), err
}

func (e *Engram) SessionSummary(ctx context.Context, project, summary string) (Observation, error) {
	return e.Save(ctx, Observation{Project: project, Type: TypeSummary, Title: "Session summary", Content: summary})
}

// engramExport is the part of `engram export` JSON the port reads.
type engramExport struct {
	Observations []engramRecord `json:"observations"`
}

type engramRecord struct {
	ID        int    `json:"id"`
	Project   string `json:"project"`
	Type      string `json:"type"`
	Scope     string `json:"scope"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	TopicKey  string `json:"topic_key,omitempty"`
	DeletedAt string `json:"deleted_at,omitempty"`
}

// Export reads the full records through `engram export`.
func (e *Engram) Export(ctx context.Context, project string) ([]Observation, error) {
	dir, err := os.MkdirTemp("", "aval-memory-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "export.json")
	if _, err := e.do(ctx, append([]string{"export", file}, projectArgs(project)...)...); err != nil {
		if unknownProject(err) {
			return nil, nil
		}
		return nil, err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var doc engramExport
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%w: engram export: %v", ErrBackend, err)
	}
	var out []Observation
	for _, o := range doc.Observations {
		if o.DeletedAt != "" {
			continue
		}
		out = append(out, Observation{ID: strconv.Itoa(o.ID), Project: o.Project, Type: o.Type, Scope: o.Scope, Title: o.Title, Content: o.Content, TopicKey: o.TopicKey})
	}
	return out, nil
}
