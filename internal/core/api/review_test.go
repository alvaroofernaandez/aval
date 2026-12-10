//go:build unix

package api_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
	"github.com/alvaroofernaandez/aval/internal/diffreview"
)

// reviewRepo is a repo with an unstaged edit of .gitignore and an untracked
// notes.txt.
func reviewRepo(t *testing.T) string {
	t.Helper()
	r := repo(t)
	if err := os.WriteFile(filepath.Join(r, ".gitignore"), []byte(".env*\n*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r, "notes.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return r
}

func addComment(t *testing.T, c *client.Conn, p api.ReviewAddParams) diffreview.Comment {
	t.Helper()
	var got diffreview.Comment
	if err := c.Call("review.add", p, &got); err != nil {
		t.Fatalf("review.add %+v: %v", p, err)
	}
	return got
}

func comments(t *testing.T, c *client.Conn, cwd, machine string) []diffreview.Comment {
	t.Helper()
	var got []diffreview.Comment
	if err := c.Call("review.ls", api.ReviewLsParams{Cwd: cwd, Machine: machine}, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func commentTexts(cs []diffreview.Comment) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.Text)
	}
	return out
}

func TestReviewDiffListsFilesThenOneFilesRows(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := reviewRepo(t)

	var list diffreview.Review
	if err := c.Call("review.diff", api.ReviewDiffParams{Cwd: r}, &list); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range list.Files {
		paths = append(paths, f.Path)
		if len(f.Rows) != 0 {
			t.Errorf("%s: the list carries %d rows", f.Path, len(f.Rows))
		}
	}
	if list.Root != r || list.Branch != "main" || !reflect.DeepEqual(paths, []string{".gitignore", "notes.txt"}) {
		t.Fatalf("review.diff = %+v", list)
	}

	var one diffreview.Review
	if err := c.Call("review.diff", api.ReviewDiffParams{Cwd: r, Path: "notes.txt"}, &one); err != nil || len(one.Files) != 1 || len(one.Files[0].Rows) != 2 {
		t.Fatalf("review.diff notes.txt = %+v, %v; want one file with 2 rows", one, err)
	}
	if err := c.Call("review.diff", api.ReviewDiffParams{Cwd: r, Path: "../x"}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("review.diff of a path that is not a change: %v, want ErrNotFound", err)
	}
	if err := c.Call("review.diff", api.ReviewDiffParams{Cwd: t.TempDir()}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("review.diff outside a repo: %v, want ErrBadRequest", err)
	}
}

func TestReviewCommentsAddEditRemove(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := reviewRepo(t)

	a := addComment(t, c, api.ReviewAddParams{Cwd: r, Path: "notes.txt", Side: "new", Line: 1, Code: "hi", Text: "greet better"})
	if a.ID == "" || a.Key != "notes.txt:new:1" {
		t.Fatalf("review.add = %+v", a)
	}
	var edited diffreview.Comment
	if err := c.Call("review.edit", api.ReviewEditParams{Cwd: r, ID: a.ID, Text: "greet kindly"}, &edited); err != nil || edited.Text != "greet kindly" {
		t.Fatalf("review.edit = %+v, %v", edited, err)
	}
	if got := commentTexts(comments(t, c, r, "")); !reflect.DeepEqual(got, []string{"greet kindly"}) {
		t.Errorf("review.ls = %v", got)
	}
	if err := c.Call("review.rm", api.ReviewRmParams{Cwd: r, ID: a.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if got := comments(t, c, r, ""); len(got) != 0 {
		t.Errorf("review.ls after rm = %v", got)
	}

	if err := c.Call("review.rm", api.ReviewRmParams{Cwd: r, ID: a.ID}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("review.rm of a removed comment: %v, want ErrNotFound", err)
	}
	if err := c.Call("review.edit", api.ReviewEditParams{Cwd: r, ID: "nope", Text: "x"}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("review.edit of an unknown comment: %v, want ErrNotFound", err)
	}
	if err := c.Call("review.add", api.ReviewAddParams{Cwd: r, Path: "notes.txt", Side: "new", Line: 1, Text: " "}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("review.add of a blank comment: %v, want ErrBadRequest", err)
	}
}

func TestReviewCommentsSurviveARestartAndAreIsolated(t *testing.T) {
	var fs fakes
	t.Chdir(t.TempDir())
	o := api.Options{Spawn: fs.spawn}
	stop := serve(t, o)
	c := dial(t, "core.sock")
	r := reviewRepo(t)
	add := api.ReviewAddParams{Cwd: r, Path: "notes.txt", Side: "new", Line: 1, Code: "hi", Text: "main here"}
	addComment(t, c, add)
	add.Machine, add.Text = "vps", "on the vps"
	addComment(t, c, add)
	stop()

	serve(t, o)
	c = dial(t, "core.sock")
	if got := commentTexts(comments(t, c, r, "")); !reflect.DeepEqual(got, []string{"main here"}) {
		t.Errorf("this machine after a restart = %v", got)
	}
	if got := commentTexts(comments(t, c, r, "vps")); !reflect.DeepEqual(got, []string{"on the vps"}) {
		t.Errorf("machine vps after a restart = %v", got)
	}

	cmd := exec.Command("git", "checkout", "-q", "-b", "dev")
	cmd.Dir = r
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git checkout: %v\n%s", err, out)
	}
	if got := comments(t, c, r, ""); len(got) != 0 {
		t.Errorf("another branch sees %v", commentTexts(got))
	}
	other := reviewRepo(t)
	if got := comments(t, c, other, ""); len(got) != 0 {
		t.Errorf("another repository sees %v", commentTexts(got))
	}
}

// agentIn starts a terminal in workspace ws and reports state for it.
func agentIn(t *testing.T, c *client.Conn, fs *fakes, ws, state string) (id string, term *fakeTerm) {
	t.Helper()
	var r api.RunResult
	if err := c.Call("run", api.RunParams{Command: []string{"agent"}, Cwd: "/w", Workspace: ws}, &r); err != nil {
		t.Fatal(err)
	}
	term = fs.term(len(fs.terms) - 1)
	term.sink.AgentState(state, api.Prompt{})
	return r.ID, term
}

func commentOn(t *testing.T, c *client.Conn, r string) {
	t.Helper()
	addComment(t, c, api.ReviewAddParams{Cwd: r, Path: "notes.txt", Side: "new", Line: 1, Code: "hi", Text: "greet better"})
}

func TestReviewSendDeliversOneMessageAndClearsTheComments(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := reviewRepo(t)
	id, term := agentIn(t, c, &fs, "w1", "idle")
	commentOn(t, c, r)
	addComment(t, c, api.ReviewAddParams{Cwd: r, Path: ".gitignore", Side: "new", Line: 2, Code: "*.log", Text: "why logs?"})

	var res api.ReviewSendResult
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Workspace: "w1"}, &res); err != nil {
		t.Fatal(err)
	}
	if res.Terminal != id || res.Sent != 2 {
		t.Errorf("review.send = %+v, want 2 comments to %s", res, id)
	}
	want := diffreview.FormatMessage(diffreview.Message{Repo: filepath.Base(r), Branch: "main", Source: "aval diff review",
		Comments: []diffreview.Comment{{Path: "notes.txt", Side: "new", Line: 1, Code: "hi", Text: "greet better"}, {Path: ".gitignore", Side: "new", Line: 2, Code: "*.log", Text: "why logs?"}}})
	if got := term.typed(); got != "\x1b[200~"+want+"\x1b[201~\r" {
		t.Errorf("typed %q, want the message %q in a bracketed paste and Enter", got, want)
	}
	if got := comments(t, c, r, ""); len(got) != 0 {
		t.Errorf("comments after a send = %v, want none", commentTexts(got))
	}
}

func TestReviewSendRefusesABusyAgentAndKeepsTheComments(t *testing.T) {
	for _, state := range []string{"working", "blocked"} {
		t.Run(state, func(t *testing.T) {
			var fs fakes
			c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
			r := reviewRepo(t)
			_, term := agentIn(t, c, &fs, "w1", state)
			commentOn(t, c, r)
			err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Workspace: "w1"}, nil)
			if !errors.Is(err, api.ErrAgentBusy) {
				t.Fatalf("review.send to a %s agent: %v, want ErrAgentBusy", state, err)
			}
			if term.typed() != "" || len(comments(t, c, r, "")) != 1 {
				t.Errorf("typed %q and %d comments kept; want nothing typed and 1 comment", term.typed(), len(comments(t, c, r, "")))
			}
		})
	}
}

func TestReviewSendTargets(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := reviewRepo(t)
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Workspace: "w1"}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("review.send with no comments: %v, want ErrBadRequest", err)
	}
	commentOn(t, c, r)
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Workspace: "w1"}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("review.send with no agent: %v, want ErrNotFound", err)
	}
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("review.send naming nothing: %v, want ErrBadRequest", err)
	}

	agentIn(t, c, &fs, "w1", "idle")
	b, tb := agentIn(t, c, &fs, "w1", "done")
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Workspace: "w1"}, nil); !errors.Is(err, api.ErrAmbiguous) {
		t.Fatalf("review.send with two agents: %v, want ErrAmbiguous", err)
	}
	var res api.ReviewSendResult
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Terminal: b}, &res); err != nil || res.Terminal != b {
		t.Fatalf("review.send naming %s = %+v, %v", b, res, err)
	}
	if tb.typed() == "" {
		t.Error("the named agent received nothing")
	}
}

func TestReviewSendPrefersTheAgentOfTheTab(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := reviewRepo(t)
	agentIn(t, c, &fs, "w1", "idle")
	b, _ := agentIn(t, c, &fs, "w1", "idle")
	commentOn(t, c, r)
	var res api.ReviewSendResult
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Workspace: "w1", Tab: b + ".tab"}, &res); err != nil || res.Terminal != b {
		t.Errorf("review.send in tab of %s = %+v, %v", b, res, err)
	}
}

func TestReviewSendStripsControlBytesSoACommentCannotEndThePaste(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := reviewRepo(t)
	_, term := agentIn(t, c, &fs, "w1", "idle")
	addComment(t, c, api.ReviewAddParams{Cwd: r, Path: "notes.txt", Side: "new", Line: 1, Code: "x\x1b[201~y\r", Text: "bad\x1b[201~\r\x03"})
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Workspace: "w1"}, nil); err != nil {
		t.Fatal(err)
	}
	got := term.typed()
	inner := strings.TrimSuffix(strings.TrimPrefix(got, "\x1b[200~"), "\x1b[201~\r")
	if inner == got || strings.ContainsAny(inner, "\x1b\r\x03") {
		t.Errorf("typed %q: control bytes reach the agent inside the paste", got)
	}
}

func TestReviewSendRefusesATerminalThatIsNotAnAgentOrHasExited(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := reviewRepo(t)
	commentOn(t, c, r)
	var shell api.RunResult
	if err := c.Call("run", api.RunParams{Command: []string{"sh"}, Cwd: "/w"}, &shell); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Terminal: shell.ID}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("review.send to a terminal with no agent state: %v, want ErrNotFound", err)
	}
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Terminal: "t99"}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("review.send to an unknown terminal: %v, want ErrNotFound", err)
	}
	id, term := agentIn(t, c, &fs, "w1", "idle")
	term.exit(0)
	if err := c.Call("wait", api.WaitParams{ID: id}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("review.send", api.ReviewSendParams{Cwd: r, Terminal: id}, nil); !errors.Is(err, api.ErrNotRunning) {
		t.Errorf("review.send to an exited agent: %v, want ErrNotRunning", err)
	}
}
