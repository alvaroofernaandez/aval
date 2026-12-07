//go:build unix

package api_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// runIn starts cmd with the given parent and workspace.
func runIn(t *testing.T, c *client.Conn, parent, workspace string, cmd ...string) (string, error) {
	t.Helper()
	var r api.RunResult
	err := c.Call("run", api.RunParams{Command: cmd, Cwd: "/w", Parent: parent, Workspace: workspace}, &r)
	return r.ID, err
}

func TestRunPlacesTerminalsInAWorkspaceUnderAParent(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	root, err := runIn(t, c, "", "task-login", "claude")
	if err != nil {
		t.Fatal(err)
	}
	child, err := runIn(t, c, root, "task-login", "go", "test")
	if err != nil {
		t.Fatal(err)
	}
	plain := run(t, c, "ls")
	byID := map[string]api.TerminalInfo{}
	for _, x := range ls(t, c) {
		byID[x.ID] = x
	}
	if x := byID[root]; x.Workspace != "task-login" || x.Parent != "" {
		t.Errorf("root = %+v, want workspace task-login and no parent", x)
	}
	if x := byID[child]; x.Workspace != "task-login" || x.Parent != root {
		t.Errorf("child = %+v, want workspace task-login and parent %s", x, root)
	}
	if x := byID[plain]; x.Workspace != "bg" {
		t.Errorf("plain = %+v, want workspace bg", x)
	}
}

func TestRunRefusesAParentThatIsNotLive(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	if _, err := runIn(t, c, "t9", "", "sh"); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("unknown parent: %v, want ErrNotFound", err)
	}
	id := run(t, c, "sh")
	fs.term(0).exit(0)
	if _, err := runIn(t, c, id, "", "sh"); !errors.Is(err, api.ErrNotRunning) {
		t.Errorf("exited parent: %v, want ErrNotRunning", err)
	}
	if _, err := runIn(t, c, "", "t1.tab", "sh"); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("a workspace id the model already uses: %v, want ErrBadRequest", err)
	}
	if got := ls(t, c); len(got) != 1 {
		t.Errorf("a refused run left terminals behind: %+v", got)
	}
}

func TestKillAParentListsItsChildrenBeforeActing(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	root := run(t, c, "claude")
	kid, _ := runIn(t, c, root, "", "sub")
	grandkid, _ := runIn(t, c, kid, "", "subsub")
	fs.term(2).exit(0) // grandkid is done: kid is the only live child of root

	err := c.Call("kill", api.KillParams{ID: root}, nil)
	var ae *api.Error
	if !errors.Is(err, api.ErrHasChildren) || !errors.As(err, &ae) {
		t.Fatalf("kill parent: %v, want ErrHasChildren", err)
	}
	// The message ends with the live children's ids after a colon.
	_, ids, _ := strings.Cut(ae.Message, ": ")
	if got := strings.Fields(ids); !slices.Equal(got, []string{kid}) {
		t.Errorf("children listed %v, want [%s]", got, kid)
	}
	for _, x := range ls(t, c) {
		if x.ID != grandkid && x.State != "alive" {
			t.Errorf("a refused kill touched %s: %+v", x.ID, x)
		}
	}

	if err := c.Call("kill", api.KillParams{ID: root, Children: true}, nil); err != nil {
		t.Fatal(err)
	}
	for _, x := range ls(t, c) {
		if x.State != "exited" {
			t.Errorf("after kill with children: %+v, want all exited", x)
		}
	}
	if err := c.Call("kill", api.KillParams{ID: kid}, nil); err != nil {
		t.Errorf("kill of an exited terminal: %v", err)
	}
}
