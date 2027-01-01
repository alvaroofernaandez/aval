package history

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func tline(ts, cwd, text string) string {
	return `{"type":"user","cwd":"` + cwd + `","timestamp":"` + ts + `","message":{"role":"user","content":"` + text + `"}}` + "\n"
}

func corpus() fstest.MapFS {
	mod := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	f := func(body string, d int) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(body), ModTime: mod.AddDate(0, 0, d)}
	}
	return fstest.MapFS{
		"-w-app/a.jsonl":    f(tline("2026-12-01T10:00:00Z", "/w/app", "fix the design hook that blocks edits")+tline("2026-12-01T10:05:00Z", "/w/app", "run the tests"), 0),
		"-w-app/b.jsonl":    f(tline("2026-11-20T10:00:00Z", "/w/app", "write the changelog for the release"), -11),
		"-w-site/c.jsonl":   f(tline("2026-10-01T09:00:00Z", "/w/my site", "deploy the docker image to staging")+"{broken\n", -61),
		"-w-site/notes.txt": f("ignored", 0),
	}
}

func build(t *testing.T, fsys fstest.MapFS) Index {
	t.Helper()
	idx, _ := Build(Index{}, []Root{{Name: "r", FS: fsys}}, nil)
	return idx
}

func ids(rs []Result) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestSearchReturnsTheExpectedSessionFirst(t *testing.T) {
	idx := build(t, corpus())
	for q, want := range map[string]string{"hook": "a", "changelog": "b", "docker staging": "c"} {
		rs := Search(idx, Query{Text: q})
		if len(rs) == 0 || rs[0].ID != want {
			t.Errorf("%q: got %v, want %s first", q, ids(rs), want)
		}
	}
}

func TestSearchToleratesATypo(t *testing.T) {
	idx := build(t, corpus())
	for _, q := range []string{"hok", "chnagelog", "dockr", "hooks"} {
		if rs := Search(idx, Query{Text: q}); len(rs) == 0 {
			t.Errorf("%q found nothing", q)
		}
	}
	if rs := Search(idx, Query{Text: "kubernetes"}); len(rs) != 0 {
		t.Errorf("unrelated query matched %v", ids(rs))
	}
}

func TestSearchRequiresEveryTerm(t *testing.T) {
	idx := build(t, corpus())
	if rs := Search(idx, Query{Text: "hook docker"}); len(rs) != 0 {
		t.Errorf("terms from two sessions matched %v", ids(rs))
	}
}

func TestResumeCommandCarriesDirectoryAndID(t *testing.T) {
	idx := build(t, corpus())
	got := map[string]string{}
	for _, q := range []string{"hook", "docker"} {
		rs := Search(idx, Query{Text: q})
		if len(rs) == 0 {
			t.Fatalf("%q found nothing", q)
		}
		got[rs[0].ID] = rs[0].Resume
	}
	if got["a"] != "cd /w/app && claude --resume a" {
		t.Errorf("a: %q", got["a"])
	}
	if got["c"] != "cd '/w/my site' && claude --resume c" {
		t.Errorf("c: %q", got["c"])
	}
}

func TestSearchFilters(t *testing.T) {
	idx := build(t, corpus())
	cases := []struct {
		name string
		q    Query
		want []string
	}{
		{"project", Query{Text: "the", Project: "site"}, []string{"c"}},
		{"since", Query{Text: "the", Since: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}, []string{"a", "b"}},
		{"limit", Query{Text: "the", Limit: 1}, []string{"a"}},
	}
	for _, c := range cases {
		if got := ids(Search(idx, c.q)); strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestBuildIsIncremental(t *testing.T) {
	fsys := corpus()
	roots := []Root{{Name: "r", FS: fsys}}
	idx, st := Build(Index{}, roots, nil)
	if st.Scanned != 3 || len(idx.Sessions) != 3 {
		t.Fatalf("first build: %+v, %d sessions", st, len(idx.Sessions))
	}
	idx, st = Build(idx, roots, nil)
	if st.Scanned != 0 || st.Kept != 3 {
		t.Errorf("unchanged: %+v", st)
	}
	fsys["-w-app/d.jsonl"] = &fstest.MapFile{Data: []byte(tline("2026-12-02T10:00:00Z", "/w/app", "brand new session")), ModTime: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}
	delete(fsys, "-w-app/b.jsonl")
	idx, st = Build(idx, roots, nil)
	if st.Scanned != 1 || st.Kept != 2 || st.Removed != 1 || len(idx.Sessions) != 3 {
		t.Errorf("one new, one gone: %+v, %d sessions", st, len(idx.Sessions))
	}
	if rs := Search(idx, Query{Text: "changelog"}); len(rs) != 0 {
		t.Errorf("removed session still found: %v", ids(rs))
	}
}

// Claude Code refuses to resume a subagent's transcript, so it is no session.
func TestBuildLeavesOutSubagentTranscripts(t *testing.T) {
	fsys := corpus()
	fsys["-w-app/a/subagents/agent-1.jsonl"] = &fstest.MapFile{Data: []byte(tline("2026-12-03T10:00:00Z", "/w/app", "explore the hook"))}
	fsys["-w-app/a/subagents/deep/agent-2.jsonl"] = &fstest.MapFile{Data: []byte(tline("2026-12-03T11:00:00Z", "/w/app", "explore the hook"))}
	if got := ids(Search(build(t, fsys), Query{Text: "hook"})); strings.Join(got, ",") != "a" {
		t.Errorf("got %v, want only the session a", got)
	}
}

func TestBlankQueryListsNewestFirst(t *testing.T) {
	idx := build(t, corpus())
	for _, c := range []struct {
		name string
		q    Query
		want string
	}{
		{"all", Query{}, "a,b,c"},
		{"spaces", Query{Text: " \t"}, "a,b,c"},
		{"limit", Query{Limit: 2}, "a,b"},
		{"before is strict", Query{Before: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)}, "c"},
		{"before with a query", Query{Text: "the", Before: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}, "b,c"},
		{"only punctuation still finds nothing", Query{Text: "!!"}, ""},
	} {
		if got := strings.Join(ids(Search(idx, c.q)), ","); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
