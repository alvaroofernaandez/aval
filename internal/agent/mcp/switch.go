package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Errors Switch returns for what it will not change.
var (
	ErrNotFound  = errors.New("mcp: no such server")
	ErrConnector = errors.New("mcp: claude.ai connectors are managed in claude.ai")
)

// listKey is the enablement list of a server: .mcp.json servers have their own.
func listKey(s Server) string {
	if s.Scope == ScopeProject {
		return "disabledMcpjsonServers"
	}
	return "disabledMcpServers"
}

// find is the server called name that project sees: a local or project server
// of that project first, then a user one.
func find(servers []Server, project, name string) (Server, error) {
	var best *Server
	rank := map[string]int{ScopeLocal: 3, ScopeProject: 2, ScopeUser: 1}
	for i := range servers {
		s := servers[i]
		if s.Name != name {
			continue
		}
		if s.Scope == ScopeConnector {
			return s, ErrConnector
		}
		if s.Scope != ScopeUser && s.Project != project {
			continue
		}
		if best == nil || rank[s.Scope] > rank[best.Scope] {
			best = &servers[i]
		}
	}
	if best == nil {
		return Server{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return *best, nil
}

// Switch turns the server name off (off true) or back on for project and
// reports whether ~/.claude.json changed. It edits only the enablement list
// of that project; the previous file is kept in ~/.claude.json.aval-mcp.bak and
// the new one replaces it in a single rename. Repeating it changes nothing.
func Switch(home, project, name string, off bool) (bool, error) {
	servers, err := List(home, project)
	if err != nil {
		return false, err
	}
	s, err := find(servers, project, name)
	if err != nil {
		return false, err
	}
	path := filepath.Join(home, ".claude.json")
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // keep every number exactly as written
	if err := dec.Decode(&doc); err != nil {
		return false, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	projects, _ := doc["projects"].(map[string]any)
	if projects == nil {
		projects = map[string]any{}
	}
	entry, _ := projects[project].(map[string]any)
	if entry == nil {
		entry = map[string]any{}
	}
	key := listKey(s)
	list, _ := entry[key].([]any)
	next, changed := toggle(list, name, off)
	if !changed {
		return false, nil
	}
	entry[key] = next
	projects[project] = entry
	doc["projects"] = projects
	return true, writeAtomic(path, raw, doc)
}

// toggle adds name to list (off) or removes every copy of it, and says whether it changed.
func toggle(list []any, name string, off bool) ([]any, bool) {
	var out []any
	found := false
	for _, v := range list {
		if v == name {
			found = true
			if !off {
				continue
			}
		}
		out = append(out, v)
	}
	switch {
	case off && !found:
		return append(out, name), true
	case !off && found:
		if out == nil {
			out = []any{}
		}
		return out, true
	}
	return list, false
}

func writeAtomic(path string, previous []byte, doc map[string]any) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := os.WriteFile(path+".aval-mcp.bak", previous, 0o600); err != nil {
		return fmt.Errorf("backup of %s: %w", path, err)
	}
	tmp := path + ".aval-mcp.tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
