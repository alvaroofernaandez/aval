// Package mcp lists the MCP servers a machine loads, what each costs in
// always-on tokens, whether it is used, and switches them on and off.
package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Scopes, in listing order.
const (
	ScopeUser      = "user"
	ScopeLocal     = "local"
	ScopeProject   = "project"
	ScopeConnector = "connector"
)

// Server is one MCP server definition. Environment and header values are kept
// out of every printable form: they can hold credentials.
type Server struct {
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	Project   string `json:"project,omitempty"`
	Transport string `json:"transport"`
	Enabled   bool   `json:"enabled"`
	Hash      string `json:"hash,omitempty"`

	def definition // what a probe needs to start or reach the server; never printed
}

// String is the one-line printable form of the server.
func (s Server) String() string {
	return fmt.Sprintf("%s [%s %s %s]", s.Name, s.Scope, s.Transport, enabledWord(s.Enabled))
}

func enabledWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// definition is the part of a server entry a probe needs.
type definition struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

func (d definition) transport() string {
	switch {
	case d.Type != "":
		return d.Type
	case d.URL != "":
		return "http"
	}
	return "stdio"
}

// hash identifies the definition, secrets included, so a cached probe is
// dropped when the server changes. Only the digest leaves this package.
func (d definition) hash() string {
	b, _ := json.Marshal(d)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

type projectEntry struct {
	Servers         map[string]definition `json:"mcpServers"`
	DisabledServers []string              `json:"disabledMcpServers"`
	DisabledJSON    []string              `json:"disabledMcpjsonServers"`
}

type claudeJSON struct {
	Servers    map[string]definition   `json:"mcpServers"`
	Connectors []string                `json:"claudeAiMcpEverConnected"`
	Projects   map[string]projectEntry `json:"projects"`
}

// readJSON reads path into v. A missing file is empty, not an error.
func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return nil
}

func has(list []string, name string) bool {
	for _, x := range list {
		if x == name {
			return true
		}
	}
	return false
}

// List reads the user, local and project servers and the claude.ai
// connectors. project is the working directory whose enablement applies to the
// user servers; every project in ~/.claude.json is listed with its own servers.
func List(home, project string) ([]Server, error) {
	var cfg claudeJSON
	if err := readJSON(filepath.Join(home, ".claude.json"), &cfg); err != nil {
		return nil, err
	}
	mk := func(name, scope, proj string, d definition, on bool) Server {
		return Server{Name: name, Scope: scope, Project: proj, Transport: d.transport(), Enabled: on, Hash: d.hash(), def: d}
	}
	cur := cfg.Projects[project]
	var out []Server
	for name, d := range cfg.Servers {
		out = append(out, mk(name, ScopeUser, "", d, !has(cur.DisabledServers, name)))
	}
	paths := map[string]bool{}
	for p := range cfg.Projects {
		paths[p] = true
	}
	if project != "" {
		paths[project] = true
	}
	for p := range paths {
		entry := cfg.Projects[p]
		for name, d := range entry.Servers {
			out = append(out, mk(name, ScopeLocal, p, d, !has(entry.DisabledServers, name)))
		}
		var file struct {
			Servers map[string]definition `json:"mcpServers"`
		}
		if err := readJSON(filepath.Join(p, ".mcp.json"), &file); err != nil {
			return nil, err
		}
		for name, d := range file.Servers {
			out = append(out, mk(name, ScopeProject, p, d, !has(entry.DisabledJSON, name)))
		}
	}
	for _, name := range cfg.Connectors {
		out = append(out, Server{Name: name, Scope: ScopeConnector, Transport: "claude.ai", Enabled: true})
	}
	order := map[string]int{ScopeUser: 0, ScopeLocal: 1, ScopeProject: 2, ScopeConnector: 3}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if order[a.Scope] != order[b.Scope] {
			return order[a.Scope] < order[b.Scope]
		}
		if a.Project != b.Project {
			return strings.Compare(a.Project, b.Project) < 0
		}
		return a.Name < b.Name
	})
	return out, nil
}
