//go:build unix

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/backup"
	"github.com/alvaroofernaandez/aval/internal/core/client"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/devmode"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
	"github.com/alvaroofernaandez/aval/internal/testenv"
)

// hubCore serves a core wired as `aval ctl serve` wires the hub, over a
// fixture HOME and an in-memory keychain, and dials it.
func hubCore(t *testing.T, env map[string]string, store secrets.Store) *client.Conn {
	t.Helper()
	t.Chdir(t.TempDir())
	e := envMap(withHomeVars(env))
	hub := coreHub(cmdIO{env: e, stderr: discard{}}, env["HOME"], func() secrets.Store { return store })
	s, err := api.Listen(api.Options{StateDir: "state", Socket: "core.sock", Spawn: api.Exec, Hub: hub})
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	t.Cleanup(func() { s.Close() })
	c, err := client.Dial("core.sock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestCoreRelayLogFiltersByProjectAndAgreesWithRelayLogJSON(t *testing.T) {
	env := map[string]string{"HOME": t.TempDir(), "XDG_STATE_HOME": t.TempDir()}
	c := hubCore(t, env, secrets.NewMemory())
	store, ok := relayStore(envMap(withHomeVars(env)))
	if !ok {
		t.Fatal("no relay store")
	}
	mine, other := t.TempDir(), t.TempDir()
	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	for i, repo := range []string{mine, other, mine} {
		if err := store.AppendMetric(statefs.Metric{At: at.Add(time.Duration(i) * time.Minute), Trigger: "auto", Action: "replace", Repo: repo}); err != nil {
			t.Fatal(err)
		}
	}

	var all []map[string]any
	if err := c.Call("relay.log", nil, &all); err != nil {
		t.Fatal(err)
	}
	r := runIn(t, env, "", "relay", "log", "--json")
	var cli []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &cli); err != nil || r.code != 0 {
		t.Fatalf("relay log --json: exit %d, %q (%v)", r.code, r.stdout, err)
	}
	if len(all) != 3 || !reflect.DeepEqual(all, cli) {
		t.Errorf("relay.log = %v\nCLI      = %v", all, cli)
	}

	var scoped []map[string]any
	if err := c.Call("relay.log", api.CwdParams{Cwd: mine}, &scoped); err != nil {
		t.Fatal(err)
	}
	if len(scoped) != 2 || scoped[0]["repo"] != mine || scoped[1]["repo"] != mine {
		t.Errorf("relay.log {cwd: mine} = %v, want the two rows of %s", scoped, mine)
	}
}

func TestCoreRelayStatusAgreesWithRelayStatusJSON(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude", "settings.json"), `{"env":{"AVAL_RELAY":"1","CLAUDE_CODE_AUTO_COMPACT_WINDOW":"233000"}}`)
	env := map[string]string{"HOME": home, "XDG_STATE_HOME": t.TempDir()}
	c := hubCore(t, env, secrets.NewMemory())

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	var core map[string]any
	if err := c.Call("relay.status", api.CwdParams{Cwd: wd}, &core); err != nil {
		t.Fatal(err)
	}
	var none map[string]any
	if err := c.Call("relay.status", nil, &none); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"repo", "paused"} {
		if _, ok := none[k]; ok {
			t.Errorf("relay.status without cwd has %s: %v", k, none)
		}
	}
	r := runIn(t, env, "", "relay", "status", "--json")
	var cli map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &cli); err != nil || r.code != 0 {
		t.Fatalf("relay status --json: exit %d, %q (%v)", r.code, r.stdout, err)
	}
	if !reflect.DeepEqual(core, cli) || core["enabled"] != true {
		t.Errorf("relay.status = %v\nCLI         = %v", core, cli)
	}
}

func TestCoreSecretsLsNeverCarriesAValue(t *testing.T) {
	store := secrets.NewMemory()
	if err := store.Set("A_KEY", "hunter2"); err != nil {
		t.Fatal(err)
	}
	c := hubCore(t, map[string]string{"HOME": t.TempDir()}, store)
	var raw json.RawMessage
	if err := c.Call("secrets.ls", nil, &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"names":["A_KEY"]}` || strings.Contains(string(raw), "hunter2") {
		t.Errorf("secrets.ls = %s, want only the name", raw)
	}
}

// A project policy only tightens (internal/agent/guard/policy.go), so the
// project layer shows on a rule raised from its built-in ask to deny.
func TestCoreGuardLevelsReportsAProjectLevel(t *testing.T) {
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(repo, ".aval", "guard.policy"), "level secrets-push deny\n")
	c := hubCore(t, map[string]string{"HOME": t.TempDir()}, secrets.NewMemory())

	levels := func(cwd string) map[string]api.GuardRule {
		t.Helper()
		var g api.GuardLevels
		if err := c.Call("guard.levels", api.CwdParams{Cwd: cwd}, &g); err != nil || len(g.Rules) == 0 {
			t.Fatalf("guard.levels(%q) = %+v (%v)", cwd, g, err)
		}
		m := map[string]api.GuardRule{}
		for _, r := range g.Rules {
			m[r.Rule] = r
		}
		return m
	}
	if got, want := levels(repo)["secrets-push"], (api.GuardRule{Rule: "secrets-push", Level: "deny", Layer: "project"}); got != want {
		t.Errorf("from the repo: %+v, want %+v", got, want)
	}
	if got := levels("")["secrets-push"]; got.Layer == "project" {
		t.Errorf("without cwd: %+v, want no project layer", got)
	}
}

func TestCoreGuardLevelsCarriesProtectedAllowedAndLastDeny(t *testing.T) {
	home, private := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(private, "guard.policy"), "protect *.pem\n")
	writeFile(t, filepath.Join(private, "guard.allow"), "rm -rf /tmp/x\n")
	last := filepath.Join(private, "guard.last-deny")
	writeFile(t, last, "secret-read\tredacted\tcat .env\nclaude\t/r/docs\n")
	when := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	if err := os.Chtimes(last, when, when); err != nil {
		t.Fatal(err)
	}
	c := hubCore(t, map[string]string{"HOME": home, "AVAL_PRIVATE_DIR": private}, secrets.NewMemory())

	var g api.GuardLevels
	if err := c.Call("guard.levels", nil, &g); err != nil {
		t.Fatal(err)
	}
	if want := []api.GuardProtected{{Glob: "*.pem", Layer: "global"}}; !reflect.DeepEqual(g.Protected, want) {
		t.Errorf("protected = %+v, want %+v", g.Protected, want)
	}
	if want := []string{"rm -rf /tmp/x"}; !reflect.DeepEqual(g.Allowed, want) {
		t.Errorf("allowed = %v, want %v", g.Allowed, want)
	}
	if want := (api.GuardDeny{Time: when, Command: "cat .env", Rule: "secret-read", Agent: "claude", Cwd: "/r/docs"}); g.Last == nil || !g.Last.Time.Equal(when) || g.Last.Exact || *g.Last != (api.GuardDeny{Time: g.Last.Time, Command: want.Command, Rule: want.Rule, Agent: want.Agent, Cwd: want.Cwd}) {
		t.Errorf("last = %+v, want %+v", g.Last, want)
	}
}

// hubReadsFixture is a repository with two notes, one lesson and one backup run.
func hubReadsFixture(t *testing.T) (repo, home string, env map[string]string) {
	t.Helper()
	repo, home = fakeMachine(t)
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(repo, ".aval", "notes.md"), "- [2026-12-07] gotcha: flaky apt (evidence: ci.yml)\n- [2026-12-08] next: ship it\n")
	writeFile(t, filepath.Join(home, "lessons", "go.md"), "---\ntriggers:\n  - '**/*.go'\n---\nRun gofmt.\n")
	seedBackup(t, home)
	return repo, home, map[string]string{"HOME": home, "AVAL_REPO": repo, "AVAL_LESSONS_DIR": filepath.Join(home, "lessons"), "XDG_STATE_HOME": filepath.Join(home, ".state")}
}

func TestCoreNotesLessonsAndBackupsReadWhatTheCLIReads(t *testing.T) {
	repo, home, env := hubReadsFixture(t)
	c := hubCore(t, env, secrets.NewMemory())

	var n []api.Note
	if err := c.Call("notes.ls", api.CwdParams{Cwd: filepath.Join(repo, ".aval")}, &n); err != nil {
		t.Fatal(err)
	}
	if want := []api.Note{{Date: "2026-12-07", Kind: "gotcha", Text: "flaky apt", Evidence: "ci.yml"}, {Date: "2026-12-08", Kind: "next", Text: "ship it"}}; !reflect.DeepEqual(n, want) {
		t.Errorf("notes.ls = %+v, want %+v", n, want)
	}
	if err := c.Call("notes.ls", api.CwdParams{Cwd: home}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("notes.ls outside a repo: %v, want bad_request", err)
	}
	var l json.RawMessage
	if err := c.Call("lessons.ls", nil, &l); err != nil || string(l) != `[{"name":"go","paths":["**/*.go"],"commands":[],"body":"Run gofmt."}]` {
		t.Errorf("lessons.ls = %s (%v)", l, err)
	}
	var b []api.Backup
	if err := c.Call("backups.ls", nil, &b); err != nil || len(b) != 1 || b[0].Entries != 1 || b[0].ID == "" || b[0].Time.IsZero() ||
		b[0].Size != int64(len("before")) || !reflect.DeepEqual(b[0].Paths, []string{filepath.Join(home, "f")}) {
		t.Errorf("backups.ls = %+v (%v), want the one seeded run with its size and path", b, err)
	}
}

func TestCoreDevLsListsTheSandboxesAvalDevLsShows(t *testing.T) {
	home := t.TempDir()
	env := withHomeVars(map[string]string{"HOME": home})
	base := devmode.BaseDir(func(k string) string { return env[k] }, home)
	writeFile(t, devmode.Sandbox{Root: filepath.Join(base, "try")}.Marker(), "")
	c := hubCore(t, env, secrets.NewMemory())

	var sb []api.Sandbox
	if err := c.Call("dev.ls", nil, &sb); err != nil || !reflect.DeepEqual(sb, []api.Sandbox{{Name: "try", Root: filepath.Join(base, "try")}}) {
		t.Errorf("dev.ls = %+v (%v), want the one sandbox under %s", sb, err, base)
	}
}

// snapshot is every file under the roots, by path, with its bytes.
func snapshot(t *testing.T, roots ...string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			files[p] = b
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func TestHubReadOnlyLeavesHomeAndRepoByteIdentical(t *testing.T) {
	repo, home, env := hubReadsFixture(t)
	store := secrets.NewMemory()
	if err := store.Set("A_KEY", "hunter2"); err != nil {
		t.Fatal(err)
	}
	c := hubCore(t, env, store)
	before := snapshot(t, repo, home)

	for _, m := range []string{"guard.levels", "secrets.ls", "relay.status", "relay.log", "doctor.run", "notes.ls", "lessons.ls", "backups.ls", "dev.ls", "update.check", "hooks.ls", "history.search"} {
		var raw json.RawMessage
		if err := c.Call(m, api.CwdParams{Cwd: repo}, &raw); err != nil {
			t.Errorf("%s: %v", m, err)
		}
		if bytes.Contains(raw, []byte("hunter2")) {
			t.Errorf("%s carries a secret value: %s", m, raw)
		}
	}
	after := snapshot(t, repo, home)
	if !reflect.DeepEqual(before, after) {
		for p := range after {
			if !bytes.Equal(before[p], after[p]) {
				t.Errorf("%s changed or appeared", p)
			}
		}
		for p := range before {
			if _, ok := after[p]; !ok {
				t.Errorf("%s was removed", p)
			}
		}
	}
}

func hookSettings(event, matcher, command string) string {
	return `{"hooks":{"` + event + `":[{"matcher":"` + matcher + `","hooks":[{"type":"command","command":"` + command + `"}]}]}}`
}

func TestCoreHooksLsListsUserProjectAndLocalHooks(t *testing.T) {
	repo, home, env := hubReadsFixture(t)
	writeFile(t, filepath.Join(home, ".claude", "settings.json"), `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"aval hook stop"}]}],"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"aval hook guard"},{"type":"command","command":"aval hook rtk"}]}]}}`)
	writeFile(t, filepath.Join(repo, ".claude", "settings.json"), hookSettings("PostToolUse", "Edit", "gofmt -l ."))
	writeFile(t, filepath.Join(repo, ".claude", "settings.local.json"), `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"aval notes"},{"type":"prompt","prompt":"Read the notes."}]}]}}`)
	c := hubCore(t, env, secrets.NewMemory())

	user := []api.Hook{
		{Event: "PreToolUse", Matcher: "Bash", Type: "command", Command: "aval hook guard", Source: "user"},
		{Event: "PreToolUse", Matcher: "Bash", Type: "command", Command: "aval hook rtk", Source: "user"},
		{Event: "Stop", Type: "command", Command: "aval hook stop", Source: "user"},
	}
	var got []api.Hook
	if err := c.Call("hooks.ls", api.CwdParams{Cwd: filepath.Join(repo, ".aval")}, &got); err != nil {
		t.Fatal(err)
	}
	want := append(append([]api.Hook{}, user...),
		api.Hook{Event: "PostToolUse", Matcher: "Edit", Type: "command", Command: "gofmt -l .", Source: "project"},
		api.Hook{Event: "SessionStart", Type: "command", Command: "aval notes", Source: "local"},
		api.Hook{Event: "SessionStart", Type: "prompt", Source: "local"})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("hooks.ls in the repo = %+v\nwant %+v", got, want)
	}
	got = nil
	if err := c.Call("hooks.ls", nil, &got); err != nil || !reflect.DeepEqual(got, user) {
		t.Errorf("hooks.ls without cwd = %+v (%v), want the user hooks only", got, err)
	}
}

func TestCoreUpdateReadsTheCacheAndHonoursTheOptOut(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	testenv.SetHome(t, cache) // macOS derives the cache dir from HOME
	t.Setenv("AVAL_NO_UPDATE_CHECK", "")
	dir, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "aval", "latest-version"), "0.8.0\n")
	writeFile(t, filepath.Join(dir, "aval", "last-update-check"), "2026-12-18T09:30:00Z")
	hub := coreHub(cmdIO{env: envMap(withHomeVars(map[string]string{"HOME": cache})), stderr: discard{}}, cache, func() secrets.Store { return secrets.NewMemory() })

	latest, checked := hub.Update("0.7.0")
	if want := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC); latest != "0.8.0" || !checked.Equal(want) {
		t.Errorf("Update = %q at %v, want 0.8.0 at %v", latest, checked, want)
	}
	if latest, _ := hub.Update("0.8.0"); latest != "" {
		t.Errorf("Update on the latest build = %q, want none", latest)
	}
	t.Setenv("AVAL_NO_UPDATE_CHECK", "1")
	if latest, _ := hub.Update("0.7.0"); latest != "" {
		t.Errorf("Update with AVAL_NO_UPDATE_CHECK = %q, want none", latest)
	}
}

// A committed run never changes, so backups.ls reads its manifest and walks its
// copies once; a new run still shows up.
func TestHubBackupsReadsAnUnchangedRunOnce(t *testing.T) {
	_, home := fakeMachine(t)
	hub := coreHub(cmdIO{env: envMap(withHomeVars(map[string]string{"HOME": home})), stderr: discard{}}, home, func() secrets.Store { return secrets.NewMemory() })
	if none, err := hub.Backups(); err != nil || len(none) != 0 {
		t.Fatalf("Backups before any run = %+v, %v", none, err)
	}
	seedBackup(t, home)
	first, err := hub.Backups()
	if err != nil || len(first) != 1 || first[0].Size == 0 {
		t.Fatalf("Backups = %+v, %v; want the new run, with a size", first, err)
	}
	st := backup.NewStore(home)
	runs, _ := st.List()
	entries, _ := st.Load(runs[0])
	for _, e := range entries {
		if e.Saved != "" {
			if err := os.RemoveAll(filepath.Join(runs[0].Dir, e.Saved)); err != nil {
				t.Fatal(err)
			}
		}
	}
	second, err := hub.Backups()
	if err != nil || len(second) != 1 || second[0].Size != first[0].Size {
		t.Fatalf("second Backups = %+v, %v; want size %d: an unchanged run was read again", second, err, first[0].Size)
	}
}

// A manifest that fails to read is not cached: the next call reads it again.
func TestHubBackupsRetriesAManifestThatFailedToRead(t *testing.T) {
	_, home := fakeMachine(t)
	seedBackup(t, home)
	runs, _ := backup.NewStore(home).List()
	manifest := filepath.Join(runs[0].Dir, "manifest.json")
	good, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, manifest, "{not json")
	hub := coreHub(cmdIO{env: envMap(withHomeVars(map[string]string{"HOME": home})), stderr: discard{}}, home, func() secrets.Store { return secrets.NewMemory() })
	if first, _ := hub.Backups(); len(first) != 1 || first[0].Size != 0 {
		t.Fatalf("Backups with a broken manifest = %+v, want one run without a size", first)
	}
	writeFile(t, manifest, string(good))
	if second, _ := hub.Backups(); len(second) != 1 || second[0].Size == 0 {
		t.Fatalf("Backups after the manifest reads = %+v, want its size", second)
	}
}

func TestCoreSecretsLsCarriesLastUseAndCodeRefs(t *testing.T) {
	repo, home, private := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(repo, ".aval", "secrets.manifest"), "GH_TOKEN=GH_TOKEN\nNEVER_USED=NEVER_USED\n")
	writeFile(t, filepath.Join(repo, "src", "a.ts"), "x\ny\nconst t = process.env.GH_TOKEN\nf(process.env.GH_TOKEN, process.env.GH_TOKEN)\n")
	first, last := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for _, u := range []secrets.Use{{Time: first, Command: "gh", Names: []string{"GH_TOKEN"}}, {Time: last, Command: "gh", Names: []string{"GH_TOKEN"}}} {
		if err := secrets.AppendUse(filepath.Join(private, "secrets.log"), u); err != nil {
			t.Fatal(err)
		}
	}
	store := secrets.NewMemory()
	_ = store.Set("GH_TOKEN", "hunter2")
	c := hubCore(t, map[string]string{"HOME": home, "AVAL_PRIVATE_DIR": private}, store)

	var got api.SecretNames
	if err := c.Call("secrets.ls", api.CwdParams{Cwd: repo}, &got); err != nil || len(got.Entries) != 2 {
		t.Fatalf("secrets.ls = %+v (%v)", got, err)
	}
	gh, never := got.Entries[0], got.Entries[1]
	if gh.LastUsed == nil || !gh.LastUsed.Equal(last) {
		t.Errorf("GH_TOKEN last_used = %v, want %v", gh.LastUsed, last)
	}
	if want := []api.SecretRef{{Path: "src/a.ts", Line: 3}, {Path: "src/a.ts", Line: 4}}; !reflect.DeepEqual(gh.Refs, want) || gh.RefsMore != 0 {
		t.Errorf("GH_TOKEN refs = %+v (+%d), want %+v", gh.Refs, gh.RefsMore, want)
	}
	if never.LastUsed != nil || never.Refs != nil {
		t.Errorf("NEVER_USED = %+v, want no last_used and no refs", never)
	}
}

func TestCoreSecretsLsCapsCodeRefsAndCountsTheRest(t *testing.T) {
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(repo, ".aval", "secrets.manifest"), "GH_TOKEN=GH_TOKEN\n")
	writeFile(t, filepath.Join(repo, "a.ts"), strings.Repeat("process.env.GH_TOKEN\n", 22))
	c := hubCore(t, map[string]string{"HOME": t.TempDir(), "AVAL_PRIVATE_DIR": t.TempDir()}, secrets.NewMemory())
	var got api.SecretNames
	if err := c.Call("secrets.ls", api.CwdParams{Cwd: repo}, &got); err != nil || len(got.Entries) != 1 {
		t.Fatalf("secrets.ls = %+v (%v)", got, err)
	}
	if e := got.Entries[0]; len(e.Refs) != 20 || e.RefsMore != 2 || e.Refs[19].Line != 20 {
		t.Errorf("refs = %d (+%d), want 20 (+2) ending at line 20", len(e.Refs), e.RefsMore)
	}
}

func TestCoreSecretsLsCarriesTheDokployTarget(t *testing.T) {
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	private := t.TempDir()
	c := hubCore(t, map[string]string{"HOME": t.TempDir(), "AVAL_PRIVATE_DIR": private}, secrets.NewMemory())
	var got api.SecretNames
	if err := c.Call("secrets.ls", api.CwdParams{Cwd: repo}, &got); err != nil || got.Dokploy != nil {
		t.Fatalf("no target: dokploy = %+v (%v), want absent", got.Dokploy, err)
	}
	pushed := time.Date(2026, 12, 18, 12, 40, 0, 0, time.UTC)
	if err := secrets.SaveDokployTarget(filepath.Join(private, "dokploy.targets"), secrets.ProjectRoot(repo), secrets.DokployTarget{URL: "https://bob:pw@d.example", App: "app-1", Pushed: &pushed}); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("secrets.ls", api.CwdParams{Cwd: repo}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Dokploy == nil || got.Dokploy.URL != "https://d.example" || got.Dokploy.App != "app-1" || got.Dokploy.Pushed == nil || !got.Dokploy.Pushed.Equal(pushed) {
		t.Errorf("dokploy = %+v, want https://d.example app-1 pushed %v", got.Dokploy, pushed)
	}
}

func TestCoreGuardWhyGivesTheHookVerdict(t *testing.T) {
	home, private, repo := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(repo, ".aval", "guard.policy"), "level secrets-push deny\n")
	writeFile(t, filepath.Join(private, "guard.allow"), "aval secrets push dokploy --app a\n")
	c := hubCore(t, map[string]string{"HOME": home, "AVAL_PRIVATE_DIR": private}, secrets.NewMemory())

	for _, tc := range []struct {
		cwd, command string
		want         api.GuardWhy
	}{
		{repo, "aval secrets push dokploy", api.GuardWhy{Decision: "deny", Rule: "secrets-push", Level: "deny", Layer: "project"}},
		{"", "aval secrets push dokploy", api.GuardWhy{Decision: "ask", Rule: "secrets-push", Level: "ask", Layer: "built-in"}},
		{"", "aval secrets push dokploy --app a", api.GuardWhy{Decision: "allow", Rule: "secrets-push", Level: "ask", Layer: "built-in", Allowed: true}},
	} {
		var got api.GuardWhy
		if err := c.Call("guard.why", api.GuardWhyParams{Cwd: tc.cwd, Command: tc.command}, &got); err != nil || got != tc.want {
			t.Errorf("guard.why(%q, %q) = %+v (%v), want %+v", tc.cwd, tc.command, got, err, tc.want)
		}
	}
	var raw json.RawMessage
	if err := c.Call("guard.why", api.GuardWhyParams{Command: "ls"}, &raw); err != nil || string(raw) != `{"decision":"allow"}` {
		t.Errorf("guard.why(ls) = %s (%v), want {\"decision\":\"allow\"}", raw, err)
	}
}

func TestCoreHistorySearchPagesMarksAndNeverSaves(t *testing.T) {
	env, projects, cache := historyEnv(t)
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	if r := runIn(t, env, "", "history", "hook"); r.code != 0 {
		t.Fatalf("aval history: exit %d, %q", r.code, r.stderr)
	}
	saved := snapshot(t, cache)
	if len(saved) == 0 {
		t.Fatal("aval history saved no index")
	}
	// Newer than the saved index: the core has to read it without saving.
	writeFile(t, filepath.Join(projects, "-repo", "n1.jsonl"), historyLine("2026-12-05T10:00:00Z", filepath.Join(repo, "sub"), "rename the widget"))
	writeFile(t, filepath.Join(projects, "-repo2", "n2.jsonl"), historyLine("2026-12-04T10:00:00Z", repo+"-other", "rename the other one"))
	c := hubCore(t, env, secrets.NewMemory())

	for _, tc := range []struct {
		name string
		p    api.HistoryParams
		ids  string
		more bool
	}{
		{"all, newest first", api.HistoryParams{}, "n1 n2 a1 s1 a2", false},
		{"a page", api.HistoryParams{Limit: 1}, "n1", true},
		{"an exact page", api.HistoryParams{Limit: 5}, "n1 n2 a1 s1 a2", false},
		{"the next page", api.HistoryParams{Limit: 1, Before: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}, "n2", true},
		{"a typo", api.HistoryParams{Query: "chnagelog"}, "a2", false},
		{"no match", api.HistoryParams{Query: "kubernetes"}, "", false},
	} {
		var got api.History
		if err := c.Call("history.search", tc.p, &got); err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		var ids []string
		for _, r := range got.Rows {
			ids = append(ids, r.ID)
		}
		if strings.Join(ids, " ") != tc.ids || got.More != tc.more || got.Rows == nil {
			t.Errorf("%s: %q more %v, want %q more %v", tc.name, ids, got.More, tc.ids, tc.more)
		}
	}

	var got api.History
	if err := c.Call("history.search", api.HistoryParams{Cwd: filepath.Join(repo, ".git"), Limit: 2}, &got); err != nil || len(got.Rows) != 2 {
		t.Fatalf("history.search with a cwd = %+v (%v), want two rows", got, err)
	}
	want := api.HistoryRow{ID: "n1", Agent: "claude", Cwd: filepath.Join(repo, "sub"), Project: "sub", Excerpt: "rename the widget",
		Last: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC), Resume: "cd " + filepath.Join(repo, "sub") + " && claude --resume n1", Here: true}
	if got.Rows[0] != want || got.Rows[1].Here {
		t.Errorf("rows = %+v\nwant %+v and no here on the sibling directory", got.Rows, want)
	}
	if !reflect.DeepEqual(saved, snapshot(t, cache)) {
		t.Error("history.search changed the cache of aval history")
	}
}

func TestCoreHistorySearchWithoutTranscriptsIsEmpty(t *testing.T) {
	c := hubCore(t, map[string]string{"HOME": t.TempDir()}, secrets.NewMemory())
	var raw json.RawMessage
	if err := c.Call("history.search", nil, &raw); err != nil || string(raw) != `{"rows":[],"more":false}` {
		t.Errorf("history.search = %s (%v), want no rows", raw, err)
	}
}
