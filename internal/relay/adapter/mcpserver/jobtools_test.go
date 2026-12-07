package mcpserver

import (
	"strings"
	"testing"
)

// fakeJobs is a Jobs that remembers what it was asked.
type fakeJobs struct{ killed, tailed []string }

func (f *fakeJobs) Run(argv []string) (string, error) { return "j00000001", nil }
func (f *fakeJobs) Status(id string) (JobStatus, error) {
	return JobStatus{ID: id, State: "running", Command: "sleep 9"}, nil
}
func (f *fakeJobs) Tail(id, chain string) (string, error) {
	f.tailed = append(f.tailed, chain)
	return "hello\n", nil
}
func (f *fakeJobs) Kill(id string) error { f.killed = append(f.killed, id); return nil }
func (f *fakeJobs) List() ([]JobStatus, error) {
	return []JobStatus{{ID: "j00000001", State: "running", Command: "sleep 9"}}, nil
}

func TestMCP_JobTools(t *testing.T) {
	fj := &fakeJobs{}
	opt := testOpts(newMem())
	opt.Jobs = fj
	got := session(t, opt,
		[2]any{"tools/list", map[string]any{}},
		call("job_run", map[string]any{"command": []string{"sleep", "9"}}),
		call("job_status", map[string]any{"id": "j00000001"}),
		call("job_tail", map[string]any{"id": "j00000001"}),
		call("job_kill", map[string]any{"id": "j00000001"}),
		call("job_list", nil),
		call("job_run", map[string]any{}))
	for _, n := range []string{"job_run", "job_status", "job_tail", "job_kill", "job_list"} {
		if !strings.Contains(string(got[1].Result), n) {
			t.Errorf("tools/list lacks %s", n)
		}
	}
	if id := body(t, text(t, got[2]))["id"]; id != "j00000001" {
		t.Errorf("job_run id = %v", id)
	}
	if st := body(t, text(t, got[3]))["state"]; st != "running" {
		t.Errorf("job_status state = %v", st)
	}
	if out := body(t, text(t, got[4]))["output"]; out != "hello\n" {
		t.Errorf("job_tail output = %v", out)
	}
	if len(fj.tailed) != 1 || fj.tailed[0] != "tree-a" {
		t.Errorf("tail chain = %v, want the server's chain", fj.tailed)
	}
	if len(fj.killed) != 1 {
		t.Errorf("killed = %v", fj.killed)
	}
	if _, bad := body(t, text(t, got[7]))["error"]; !bad {
		t.Errorf("job_run without a command did not report an error: %s", text(t, got[7]))
	}
}

func TestMCP_JobToolsWithoutJobs(t *testing.T) {
	got := session(t, testOpts(newMem()), call("job_list", nil))
	if _, bad := body(t, text(t, got[1]))["error"]; !bad {
		t.Errorf("job_list without Jobs: %s", text(t, got[1]))
	}
}
