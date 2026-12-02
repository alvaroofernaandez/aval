package doctor

// Secret migration (aval doctor --security --fix). A stdio MCP server with a
// literal token in env gets the value copied into the keychain and its entry
// rewritten to `aval secrets exec VAR=NAME -- <original command>`. An http/sse
// server with a literal header gets the value in the keychain, the header out of
// `headers` and `"headersHelper": "aval secrets headers Header=NAME,..."`.
// The value of a secret flag (`--token=V`, `--token V`) goes the same way and
// the argument becomes `{{secret:NAME}}`, which `aval secrets exec` expands in
// the child argv. Values never appear in a returned message.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

type secretSet struct{ name, value string }

// namer picks the keychain name for a secret from its base name and value.
type namer func(base, value string) string

// allocator hands out keychain names that are unique within one migration run:
// a name taken by a different value, here or already in the store, gets a
// numeric suffix, so no Set overwrites another secret. The same value reuses its name.
type allocator struct {
	store secrets.Store
	used  map[string]string
}

func (a *allocator) name(base, value string) string {
	for i := 1; ; i++ {
		n := base
		if i > 1 {
			n = fmt.Sprintf("%s-%d", base, i)
		}
		if v, ok := a.used[n]; ok {
			if v == value {
				return n
			}
			continue
		}
		if got, err := a.store.Get(n); err == nil && got != value {
			continue
		}
		a.used[n] = value
		return n
	}
}

// Moved is one env key that went to the keychain. It carries no value.
type Moved struct{ Server, Key, Name string }

// MigrateSecrets rewrites every config file that holds an inline env secret.
// before is called with the file's path and a redacted copy of it (every secret
// value replaced by "<keychain:NAME>") just before it is written, so the caller
// can keep that as the backup, which never holds a token; if it fails nothing
// is written. Each value is stored and read back before the file is rewritten. The result names what moved
// as server, key and keychain name, never a value. A second run finds nothing to do.
func MigrateSecrets(opt Options, store secrets.Store, before func(path string, redacted []byte) error) ([]Moved, error) {
	var moved []Moved
	alloc := &allocator{store: store, used: map[string]string{}}
	for _, path := range mcpFiles(opt) {
		doc, err := readJSONNumbers(path)
		if err != nil {
			continue
		}
		redacted, err := redactedCopy(doc)
		if err != nil {
			return moved, err
		}
		var sets []secretSet
		var names []Moved
		eachServer(doc, func(name string, srv map[string]any) {
			s, n := migrateServer(name, srv, false, alloc.name)
			sets, names = append(sets, s...), append(names, n...)
		})
		if len(sets) == 0 {
			continue
		}
		if err := before(path, redacted); err != nil {
			return moved, fmt.Errorf("doctor: back up %s: %w", path, err)
		}
		for _, s := range sets {
			if err := store.Set(s.name, s.value); err != nil {
				return moved, fmt.Errorf("doctor: store %s: %w", s.name, err)
			}
			if got, err := store.Get(s.name); err != nil || got != s.value {
				return moved, fmt.Errorf("doctor: %s did not read back from the keychain; %s left untouched", s.name, path)
			}
		}
		if err := writeJSONAtomic(path, doc); err != nil {
			return moved, err
		}
		moved = append(moved, names...)
	}
	return moved, nil
}

// mcpFiles lists the files that can declare MCP servers, in a stable order.
func mcpFiles(opt Options) []string {
	files := map[string]bool{filepath.Join(opt.Repo, ".mcp.json"): true}
	claudeJSON := filepath.Join(opt.Home, ".claude.json")
	if m, err := readJSON(claudeJSON); err == nil {
		files[claudeJSON] = true
		projects, _ := m["projects"].(map[string]any)
		for p := range projects {
			files[filepath.Join(p, ".mcp.json")] = true
		}
	}
	out := make([]string, 0, len(files))
	for f := range files {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// eachServer visits the servers of a document: its own and each project's.
func eachServer(doc map[string]any, visit func(name string, srv map[string]any)) {
	each := func(servers map[string]any) {
		names := make([]string, 0, len(servers))
		for n := range servers {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if srv, ok := servers[n].(map[string]any); ok {
				visit(n, srv)
			}
		}
	}
	top, _ := doc["mcpServers"].(map[string]any)
	each(top)
	projects, _ := doc["projects"].(map[string]any)
	for _, p := range projects {
		pm, _ := p.(map[string]any)
		ps, _ := pm["mcpServers"].(map[string]any)
		each(ps)
	}
}

// migrateServer rewrites one server in place (a stdio one by its env, an
// http/sse one by its headers) and returns the secrets to store and the
// "server KEY" labels.
func migrateServer(server string, srv map[string]any, redact bool, nameOf namer) ([]secretSet, []Moved) {
	if cmd, _ := srv["command"].(string); cmd == "" {
		return migrateHeaders(server, srv, redact, nameOf)
	}
	return migrateStdio(server, srv, redact, nameOf)
}

const headersHelper = "aval secrets headers "

// migrateHeaders moves the literal header values of an http/sse server into the
// keychain: the header leaves headers and headersHelper rebuilds it at connect
// time. A header Claude Code cannot get back through our helper (a name that is
// not shell-safe, or another headersHelper that already owns the headers) stays.
func migrateHeaders(server string, srv map[string]any, redact bool, nameOf namer) ([]secretSet, []Moved) {
	headers, _ := srv["headers"].(map[string]any)
	helper, _ := srv["headersHelper"].(string)
	if len(headers) == 0 || helper != "" && !strings.HasPrefix(helper, headersHelper) {
		return nil, nil
	}
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sets []secretSet
	var maps []string
	var labels []Moved
	for _, k := range keys {
		v, _ := headers[k].(string)
		if !secrets.ValidName(k) || !literalHeaderSecret(k, v) {
			continue
		}
		name := nameOf(secretNameFor(server, k), v)
		sets = append(sets, secretSet{name, v})
		maps = append(maps, k+"="+name)
		labels = append(labels, Moved{server, k, name})
		if redact {
			headers[k] = "<keychain:" + name + ">"
		} else {
			delete(headers, k)
		}
	}
	if len(sets) == 0 || redact {
		return sets, labels
	}
	if len(headers) == 0 {
		delete(srv, "headers")
	}
	if helper == "" {
		helper = headersHelper
	} else {
		helper += ","
	}
	srv["headersHelper"] = helper + strings.Join(maps, ",")
	return sets, labels
}

// migrateStdio rewrites one stdio server in place and returns the secrets to
// store and the "server KEY" labels.
func migrateStdio(server string, srv map[string]any, redact bool, nameOf namer) ([]secretSet, []Moved) {
	env, _ := srv["env"].(map[string]any)
	var flags []argSecret
	for _, a := range argSecrets(srv) {
		if a.flag {
			flags = append(flags, a)
		}
	}
	if len(env) == 0 && len(flags) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sets []secretSet
	var maps []string
	var labels []Moved
	for _, k := range keys {
		v, _ := env[k].(string)
		if v == "" || !literalSecret(k, v) {
			continue
		}
		name := nameOf(secretNameFor(server, k), v)
		sets = append(sets, secretSet{name, v})
		maps = append(maps, k+"="+name)
		labels = append(labels, Moved{server, k, name})
		if redact {
			env[k] = "<keychain:" + name + ">"
		} else {
			delete(env, k)
		}
	}
	args, _ := srv["args"].([]any)
	flagSets, flagLabels := migrateFlags(server, args, flags, redact, nameOf)
	sets, labels = append(sets, flagSets...), append(labels, flagLabels...)
	if len(sets) == 0 || redact {
		return sets, labels
	}
	if len(env) == 0 {
		delete(srv, "env")
	}
	wrapExec(srv, args, strings.Join(maps, ","))
	return sets, labels
}

// migrateFlags replaces the value of each secret flag, in args, with a
// {{secret:NAME}} placeholder (or a <keychain:NAME> one in a redacted copy).
func migrateFlags(server string, args []any, flags []argSecret, redact bool, nameOf namer) ([]secretSet, []Moved) {
	var sets []secretSet
	var labels []Moved
	for _, f := range flags {
		name := nameOf(secretNameFor(server, strings.TrimLeft(f.key, "-")), f.value)
		sets = append(sets, secretSet{name, f.value})
		labels = append(labels, Moved{server, f.key, name})
		arg, _ := args[f.idx].(string)
		repl := secrets.Placeholder(name)
		if redact {
			repl = "<keychain:" + name + ">"
		}
		args[f.idx] = arg[:len(arg)-len(f.value)] + repl
	}
	return sets, labels
}

// wrapExec makes the server run under `aval secrets exec [mapping] --`, or adds
// mapping to the wrapper it already has.
func wrapExec(srv map[string]any, args []any, mapping string) {
	if dash, ok := wrapperDash(srv, args); ok {
		switch {
		case mapping == "":
		case dash == 3:
			args[2] = fmt.Sprint(args[2]) + "," + mapping
		default:
			args = slices.Insert(args, 2, any(mapping))
		}
		srv["args"] = args
		return
	}
	wrapped := []any{"secrets", "exec"}
	if mapping != "" {
		wrapped = append(wrapped, mapping)
	}
	cmd, _ := srv["command"].(string)
	srv["args"] = append(append(wrapped, "--", cmd), args...)
	srv["command"] = "aval"
}

// secretNameFor is the keychain name of a server's env key: legal characters only.
func secretNameFor(server, key string) string {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if secrets.ValidName(string(r)) || r == '-' {
				return r
			}
			return '_'
		}, s)
	}
	return strings.TrimLeft(clean(server)+"."+clean(key), "-")
}

func readJSONNumbers(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

// writeJSONAtomic writes next to the file and renames over it, keeping its mode.
func writeJSONAtomic(path string, doc map[string]any) error {
	b, err := marshalIndent(doc)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".aval-secrets-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// redactedCopy is doc as JSON with each migratable secret replaced by a
// "<keychain:NAME>" placeholder, on a deep copy: doc is untouched.
func redactedCopy(doc map[string]any) ([]byte, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var cp map[string]any
	if err := dec.Decode(&cp); err != nil {
		return nil, err
	}
	eachServer(cp, func(name string, srv map[string]any) {
		migrateServer(name, srv, true, func(base, _ string) string { return base })
		redactRest(srv)
	})
	return marshalIndent(cp)
}

// redactRest blanks every value the check still reports after migrateServer
// named what it can: a header whose name is not shell-safe or that another
// headersHelper owns, a bare KEY=VALUE arg. The backup never holds one.
func redactRest(srv map[string]any) {
	const mask = "<redacted>"
	headers, _ := srv["headers"].(map[string]any)
	for k, v := range headers {
		if s, _ := v.(string); !strings.HasPrefix(s, "<keychain:") && literalHeaderSecret(k, s) {
			headers[k] = mask
		}
	}
	args, _ := srv["args"].([]any)
	for _, a := range argSecrets(srv) {
		if arg, _ := args[a.idx].(string); !strings.HasPrefix(a.value, "<keychain:") {
			args[a.idx] = arg[:len(arg)-len(a.value)] + mask
		}
	}
}

// marshalIndent keeps <, > and & as they are (a URL with & must not turn into
// &) and ends with a newline.
func marshalIndent(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
