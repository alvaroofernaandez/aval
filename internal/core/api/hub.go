package api

import (
	"encoding/json"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// Hub holds the sources of the hub's read-only methods; cmd/aval wires them,
// because this package may not import internal/agent/*. A nil source answers
// an empty result. None writes: guard levels, secret values and releases stay
// CLI-only.
type Hub struct {
	// GuardLevels is every guard rule's level read from the directory cwd as
	// the hook reads it, with the preset, protected paths, allow-list and last
	// deny; cwd "" reads the global layers only.
	GuardLevels func(cwd string) GuardLevels
	// GuardWhy is how the guard hook decides command from cwd; cwd "" reads
	// the global layers only.
	GuardWhy func(cwd, command string) GuardWhy
	// SecretNames lists the stored secret names, never a value.
	SecretNames func() ([]string, error)
	// SecretManifest is the secrets manifest of the repository holding cwd.
	SecretManifest func(cwd string) ([]secrets.Entry, error)
	// SecretUses is the `aval secrets exec` usage log, oldest first.
	SecretUses func() ([]secrets.Use, error)
	// SecretRefs is every line of the repository holding cwd that reads a
	// variable, paths relative to its root.
	SecretRefs func(cwd string) ([]secrets.Need, error)
	// DokployTarget is the recorded Dokploy target of the repository holding cwd.
	DokployTarget func(cwd string) (secrets.DokployTarget, error)
	// RelayStatus is the object `aval relay status --json` prints from cwd;
	// cwd "" leaves out repo and paused, which belong to a project.
	RelayStatus func(cwd string) (json.RawMessage, error)
	// RelayNoteSet switches the relay handoff note and answers the note the
	// next boundary uses, "on" or "off".
	RelayNoteSet func(on bool) (string, error)
	// RelayLog is the rows `aval relay log --json` prints, oldest first; with
	// cwd, only the relays that ran in the repository holding it.
	RelayLog func(cwd string) (json.RawMessage, error)
	// Doctor is `aval doctor --json` without --fix or --security; its error is
	// one the checks could not start with, such as no aval repository.
	Doctor func() ([]doctor.Result, error)
	// Notes is the notes of the repository holding cwd, oldest first; ok is
	// false when cwd is in no repository.
	Notes func(cwd string) (notes []Note, ok bool)
	// Lessons is every lesson the lessons hook loads, sorted by name.
	Lessons func() []Lesson
	// Backups is every backup run, newest first.
	Backups func() ([]Backup, error)
	// Sandboxes is every dev-mode sandbox, by name.
	Sandboxes func() ([]Sandbox, error)
	// Update is the cached update notice for the build current: the newer
	// version the last check saw ("" for none or when checks are off) and the
	// time of the last check attempt (zero for none). Never the network.
	Update func(current string) (latest string, checked time.Time)
	// Hooks is the Claude Code hooks of the user and, with cwd, of the
	// repository holding it, in the order user, project, local.
	Hooks func(cwd string) []Hook
	// History is a page of the past agent sessions; p.Limit is always set.
	History func(p HistoryParams) History
}

// RelayNoteParams is relay.note.set's request; On is required.
type RelayNoteParams struct {
	On *bool `json:"on"`
}

// RelayNote is relay.note.set's answer.
type RelayNote struct {
	Note string `json:"note"`
}

// CwdParams names the project a hub read is about: Cwd is an absolute
// directory inside it, or empty for none.
type CwdParams struct {
	Cwd string `json:"cwd,omitempty"`
}

// GuardRule is one rule's level (deny, ask or allow) and the layer that set
// it (built-in, global or project).
type GuardRule struct {
	Rule  string `json:"rule"`
	Level string `json:"level"`
	Layer string `json:"layer"`
}

// GuardLevels is the guard.levels result. Preset and Last are absent when
// there is none; Protected and Allowed when empty or unreadable.
type GuardLevels struct {
	Rules     []GuardRule      `json:"rules"`
	Preset    string           `json:"preset,omitempty"`
	Protected []GuardProtected `json:"protected,omitempty"`
	Allowed   []string         `json:"allowed,omitempty"`
	Last      *GuardDeny       `json:"last,omitempty"`
}

// GuardProtected is one protect glob and the layer (global or project) that holds it.
type GuardProtected struct {
	Glob  string `json:"glob"`
	Layer string `json:"layer"`
}

// GuardDeny is the last command the guard denied. Time is when it was
// recorded; Exact is false when the command was redacted or cut.
type GuardDeny struct {
	Time    time.Time `json:"time"`
	Command string    `json:"command"`
	Rule    string    `json:"rule"`
	Exact   bool      `json:"exact"`
	Agent   string    `json:"agent,omitempty"`
	Cwd     string    `json:"cwd,omitempty"`
}

// SecretNames is the secrets.ls result: the names sorted and, with a cwd,
// each manifest entry with its state. Never a value.
type SecretNames struct {
	Names   []string      `json:"names"`
	Entries []SecretEntry `json:"entries,omitempty"`
	// Dokploy is where the repository last pushed with `aval secrets push dokploy`.
	Dokploy *secrets.DokployTarget `json:"dokploy,omitempty"`
}

// SecretEntry is one manifest entry's state: pending, stored or missing.
// Reason is why a pending one was requested.
type SecretEntry struct {
	Name   string `json:"name"`
	Var    string `json:"var,omitempty"`
	Env    string `json:"env,omitempty"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// LastUsed is the newest `aval secrets exec` that injected it.
	LastUsed *time.Time `json:"last_used,omitempty"`
	// Refs are where the repository's code reads its variable, at most
	// maxSecretRefs; RefsMore counts the ones left out.
	Refs     []SecretRef `json:"refs,omitempty"`
	RefsMore int         `json:"refs_more,omitempty"`
}

// SecretRef is one line of the repository that reads a secret's variable:
// Path is slash-separated and relative to the repository root, Line 1-based.
type SecretRef struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// Note is one line of a repository's .aval/notes.md.
type Note struct {
	Date     string `json:"date"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	Evidence string `json:"evidence,omitempty"`
}

// Lesson is one lesson file: its triggers as written and its body.
type Lesson struct {
	Name     string   `json:"name"`
	Paths    []string `json:"paths"`
	Commands []string `json:"commands"`
	Body     string   `json:"body"`
}

// Backup is one run of ~/.aval-backup. Size is the bytes of its saved copies
// and Paths the paths it touched; a legacy run, with no manifest, has neither.
type Backup struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Entries int       `json:"entries"`
	Pinned  bool      `json:"pinned"`
	Failed  bool      `json:"failed"`
	Pending bool      `json:"pending"`
	Legacy  bool      `json:"legacy"`
	Reason  string    `json:"reason,omitempty"`
	Origin  string    `json:"origin,omitempty"`
	Size    int64     `json:"size,omitempty"`
	Paths   []string  `json:"paths,omitempty"`
}

// Sandbox is one dev-mode sandbox; Ready is false until its first install finished.
type Sandbox struct {
	Name  string `json:"name"`
	Root  string `json:"root"`
	Ready bool   `json:"ready"`
}

// UpdateCheck is the update.check result. Channel is the build's release
// channel (stable, prerelease or dev), which the update notice follows.
type UpdateCheck struct {
	Current string    `json:"current"`
	Latest  string    `json:"latest,omitempty"`
	Channel string    `json:"channel"`
	Checked time.Time `json:"checked,omitzero"`
}

// Hook is one hook handler Claude Code runs. Type is the handler's kind as
// written (command, prompt, ...); Command is "" for one that runs no command.
// Source is the settings file it comes from: user, project or local.
type Hook struct {
	Event   string `json:"event"`
	Matcher string `json:"matcher"`
	Type    string `json:"type"`
	Command string `json:"command"`
	Source  string `json:"source"`
}

// GuardWhyParams ask how the guard hook decides Command from Cwd; Cwd is optional.
type GuardWhyParams struct {
	Cwd     string `json:"cwd,omitempty"`
	Command string `json:"command"`
}

// GuardWhy is the guard.why result: Decision is the hook's verdict (allow,
// ask or deny); the rest are absent when no rule matches. Allowed is true
// when the allow-list let the command pass the rule named.
type GuardWhy struct {
	Decision string `json:"decision"`
	Rule     string `json:"rule,omitempty"`
	Level    string `json:"level,omitempty"`
	Layer    string `json:"layer,omitempty"`
	Allowed  bool   `json:"allowed,omitempty"`
}

// The limit of a history.search page: the default when the request has none
// and the most it may ask for.
const (
	HistoryLimit    = 50
	HistoryLimitMax = 200
)

// HistoryParams are the request of history.search. An empty Query lists every
// session, Before keeps the ones last active earlier, and Cwd only marks rows.
type HistoryParams struct {
	Query  string    `json:"query,omitempty"`
	Cwd    string    `json:"cwd,omitempty"`
	Limit  int       `json:"limit,omitempty"`
	Before time.Time `json:"before,omitzero"`
}

// History is the history.search result; More is true when rows were left out.
type History struct {
	Rows []HistoryRow `json:"rows"`
	More bool         `json:"more"`
}

// HistoryRow is one past session. Excerpt is its first prompt with credentials
// masked, Resume the shell line that resumes it, and Here whether it ran inside
// the repository of the request's cwd.
type HistoryRow struct {
	ID      string    `json:"id"`
	Agent   string    `json:"agent"`
	Cwd     string    `json:"cwd"`
	Project string    `json:"project"`
	Excerpt string    `json:"excerpt"`
	Last    time.Time `json:"last"`
	Resume  string    `json:"resume"`
	Here    bool      `json:"here,omitempty"`
}
