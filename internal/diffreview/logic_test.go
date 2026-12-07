package diffreview

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// The cases port config/herdr-app/mods/diff-review/logic.test.js one for one.

var sample = strings.Join([]string{
	"diff --git a/src/a.js b/src/a.js",
	"index 111..222 100644",
	"--- a/src/a.js",
	"+++ b/src/a.js",
	"@@ -1,3 +1,4 @@ function a() {",
	" const x = 1;",
	"-const y = 2;",
	"+const y = 3;",
	"+const z = 4;",
	" return x;",
	"@@ -10,2 +11,2 @@",
	" a",
	"-b",
	"+c",
	"\\ No newline at end of file",
	"diff --git a/new.txt b/new.txt",
	"new file mode 100644",
	"index 000..333",
	"--- /dev/null",
	"+++ b/new.txt",
	"@@ -0,0 +1 @@",
	"+hello",
	"diff --git a/gone.txt b/gone.txt",
	"deleted file mode 100644",
	"--- a/gone.txt",
	"+++ /dev/null",
	"@@ -1 +0,0 @@",
	"-bye",
	"diff --git a/img.png b/img.png",
	"Binary files a/img.png and b/img.png differ",
	"",
}, "\n")

func TestParseSplitsFilesWithStatusAndPaths(t *testing.T) {
	type fileHead struct {
		Path, Status string
		Binary       bool
	}
	var got []fileHead
	for _, f := range Parse(sample) {
		got = append(got, fileHead{f.Path, f.Status, f.Binary})
	}
	want := []fileHead{{"src/a.js", "M", false}, {"new.txt", "A", false}, {"gone.txt", "D", false}, {"img.png", "M", true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files = %+v, want %+v", got, want)
	}
}

func TestParseNumbersOldAndNewLinesPerHunk(t *testing.T) {
	files := Parse(sample)
	if len(files) == 0 {
		t.Fatal("no files parsed")
	}
	want := []Row{
		{"@", 0, 0, "@@ -1,3 +1,4 @@ function a() {"},
		{" ", 1, 1, "const x = 1;"},
		{"-", 2, 0, "const y = 2;"},
		{"+", 0, 2, "const y = 3;"},
		{"+", 0, 3, "const z = 4;"},
		{" ", 3, 4, "return x;"},
		{"@", 0, 0, "@@ -10,2 +11,2 @@"},
		{" ", 10, 11, "a"},
		{"-", 11, 0, "b"},
		{"+", 0, 12, "c"},
		{"\\", 0, 0, "\\ No newline at end of file"},
	}
	if got := files[0].Rows; !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v\nwant   %+v", got, want)
	}
}

func TestParseHandlesOneLineHunksWithoutCounts(t *testing.T) {
	files := Parse(sample)
	if len(files) < 3 {
		t.Fatalf("parsed %d files, want 4", len(files))
	}
	if got, want := files[1].Rows[len(files[1].Rows)-1], (Row{Kind: "+", New: 1, Text: "hello"}); got != want {
		t.Errorf("added last row = %+v, want %+v", got, want)
	}
	if got, want := files[2].Rows[len(files[2].Rows)-1], (Row{Kind: "-", Old: 1, Text: "bye"}); got != want {
		t.Errorf("deleted last row = %+v, want %+v", got, want)
	}
}

func TestParseReadsRenames(t *testing.T) {
	files := Parse("diff --git a/x b/y\nsimilarity index 90%\nrename from x\nrename to y\n")
	if len(files) != 1 {
		t.Fatalf("parsed %d files, want 1", len(files))
	}
	if f := files[0]; f.Path != "y" || f.OldPath != "x" || f.Status != "R" {
		t.Errorf("rename = %+v, want path y, old x, status R", f)
	}
}

func TestParseExpandsTabsSoTheyRender(t *testing.T) {
	files := Parse("diff --git a/t b/t\n--- a/t\n+++ b/t\n@@ -1 +1 @@\n-\tx\n+ab\ty\n")
	if len(files) != 1 || len(files[0].Rows) != 3 {
		t.Fatalf("parsed %+v", files)
	}
	rows := files[0].Rows
	if rows[1].Text != "    x" || rows[2].Text != "ab  y" {
		t.Errorf("texts = %q, %q; want %q, %q", rows[1].Text, rows[2].Text, "    x", "ab  y")
	}
}

func TestParseCountsAddedAndRemovedLines(t *testing.T) {
	files := Parse(sample)
	if len(files) == 0 {
		t.Fatal("no files parsed")
	}
	if f := files[0]; f.Add != 3 || f.Del != 2 {
		t.Errorf("src/a.js add/del = %d/%d, want 3/2", f.Add, f.Del)
	}
}

func TestAddedFileRowsNumbersAnUntrackedFileAsAllAdded(t *testing.T) {
	want := []Row{{Kind: "@", Text: "@@ -0,0 +1,2 @@"}, {Kind: "+", New: 1, Text: "one"}, {Kind: "+", New: 2, Text: "two"}}
	if got := AddedFileRows("one\ntwo\n"); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
}

func TestCommentKeyIdentifiesALineBySideAndNumber(t *testing.T) {
	for _, c := range []struct {
		row  Row
		want string
		ok   bool
	}{
		{Row{Kind: "+", New: 3}, "a.js:new:3", true},
		{Row{Kind: " ", Old: 2, New: 3}, "a.js:new:3", true},
		{Row{Kind: "-", Old: 2}, "a.js:old:2", true},
		{Row{Kind: "@"}, "", false},
	} {
		if got, ok := CommentKey("a.js", c.row); got != c.want || ok != c.ok {
			t.Errorf("CommentKey(%+v) = %q, %v; want %q, %v", c.row, got, ok, c.want, c.ok)
		}
	}
}

func TestFormatMessageListsCommentsInFileAndLineOrderWithTheCode(t *testing.T) {
	got := FormatMessage(Message{Repo: "aval", Branch: "main", Source: "Herdr diff-review", Comments: []Comment{
		{Path: "b.js", Side: "new", Line: 9, Code: "  return 1;", Text: "use a const"},
		{Path: "a.js", Side: "old", Line: 4, Code: "old()", Text: "why removed?"},
		{Path: "a.js", Side: "new", Line: 2, Code: "x()", Text: "rename"},
	}})
	want := strings.Join([]string{
		"Review comments on aval@main (from Herdr diff-review):",
		"",
		"1. a.js:2 — rename",
		"   > x()",
		"2. a.js:4 (removed line) — why removed?",
		"   > old()",
		"3. b.js:9 — use a const",
		"   > return 1;",
	}, "\n")
	if got != want {
		t.Errorf("message =\n%s\nwant\n%s", got, want)
	}
}

func TestFormatMessageIndentsMultiLineCommentsUnderTheirNumber(t *testing.T) {
	got := FormatMessage(Message{Repo: "r", Branch: "b", Source: "x", Comments: []Comment{{Path: "a", Side: "new", Line: 1, Code: "c", Text: "one\ntwo"}}})
	if !strings.HasSuffix(got, "1. a:1 — one\n   two\n   > c") {
		t.Errorf("message = %q", got)
	}
}

func agent(address, tab, status, space string) Agent {
	return Agent{Address: address, Tab: tab, Space: space, Status: status}
}

func addresses(as []Agent) []string {
	out := []string{}
	for _, a := range as {
		out = append(out, a.Address)
	}
	return out
}

func TestPickTargets(t *testing.T) {
	for _, c := range []struct {
		name      string
		agents    []Agent
		space     string
		tab       string
		chosen    string
		wantList  []string
		wantFirst string
	}{
		{"own tab first, then idle/done, blocked, working",
			[]Agent{agent("t1", "tabA", "working", "s1"), agent("t2", "tabA", "blocked", "s1"), agent("t3", "tabA", "idle", "s1"), agent("t4", "tabB", "idle", "s1"), agent("t9", "x", "idle", "s2")},
			"s1", "tabA", "", []string{"t3", "t2", "t1"}, "t3"},
		{"falls back to the space when the tab has no agent",
			[]Agent{agent("t4", "tabB", "working", "s1"), agent("t5", "tabC", "done", "s1"), agent("t9", "x", "idle", "s2")},
			"s1", "mine", "", []string{"t5", "t4"}, "t5"},
		{"keeps a still-valid chosen target",
			[]Agent{agent("t3", "tabA", "idle", "s1"), agent("t2", "tabA", "blocked", "s1")},
			"s1", "tabA", "t2", []string{"t3", "t2"}, "t2"},
		{"drops a chosen target that is gone",
			[]Agent{agent("t3", "tabA", "idle", "s1"), agent("t2", "tabA", "blocked", "s1")},
			"s1", "tabA", "gone", []string{"t3", "t2"}, "t3"},
		{"no agent has no preferred target", nil, "s1", "t", "", []string{}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			list, first := PickTargets(c.agents, c.space, c.tab, c.chosen)
			if got := addresses(list); !reflect.DeepEqual(got, c.wantList) || first != c.wantFirst {
				t.Errorf("PickTargets = %v, %q; want %v, %q", got, first, c.wantList, c.wantFirst)
			}
		})
	}
}

func TestSendBlocker(t *testing.T) {
	for _, c := range []struct {
		name string
		a    *Agent
		want error
	}{
		{"working", &Agent{Status: "working"}, ErrAgentWorking},
		{"blocked", &Agent{Status: "blocked"}, ErrAgentBlocked},
		{"idle", &Agent{Status: "idle"}, nil},
		{"done", &Agent{Status: "done"}, nil},
		{"none", nil, ErrNoAgent},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := SendBlocker(c.a)
			if c.want == nil && got != nil || c.want != nil && !errors.Is(got, c.want) {
				t.Errorf("SendBlocker = %v, want %v", got, c.want)
			}
		})
	}
}

func TestStoreKeyIsPerMachineRepoAndBranch(t *testing.T) {
	if got := StoreKey("", "/r", "main"); got != "diff-review::/r@main" {
		t.Errorf("no machine: %q", got)
	}
	if got := StoreKey("vps", "/r", "dev"); got != "diff-review:vps:/r@dev" {
		t.Errorf("machine vps: %q", got)
	}
}
