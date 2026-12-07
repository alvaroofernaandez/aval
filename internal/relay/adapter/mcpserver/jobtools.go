package mcpserver

import "encoding/json"

func jobToolList(tool func(name, desc string, schema map[string]any) any) []any {
	id := obj(map[string]any{"id": map[string]any{"type": "string"}}, "id")
	return []any{
		tool("job_run", "Start a command as a durable background job that outlives this chat. Returns its id.",
			obj(map[string]any{"command": list("The command and its arguments.")}, "command")),
		tool("job_status", "State of a job: running, finished (with exit_code) or lost.", id),
		tool("job_tail", "Output of a job this chat has not read yet, secrets masked.", id),
		tool("job_kill", "Stop a job and everything it started.", id),
		tool("job_list", "Every job, oldest first.", obj(map[string]any{})),
	}
}

// jobCall runs a job tool; ok is false when name is not one.
func (s *server) jobCall(name string, raw json.RawMessage) (body any, bad, ok bool) {
	switch name {
	case "job_run", "job_status", "job_tail", "job_kill", "job_list":
	default:
		return nil, false, false
	}
	if s.opt.Jobs == nil {
		return map[string]any{"error": "jobs are not available in this server"}, true, true
	}
	var a struct {
		ID      string   `json:"id"`
		Command []string `json:"command"`
	}
	_ = json.Unmarshal(raw, &a)
	var v any
	var err error
	switch name {
	case "job_run":
		if len(a.Command) == 0 {
			return map[string]any{"error": "command is required"}, true, true
		}
		var id string
		if id, err = s.opt.Jobs.Run(a.Command); err == nil {
			v = map[string]any{"id": id}
		}
	case "job_status":
		v, err = s.opt.Jobs.Status(a.ID)
	case "job_tail":
		var out string
		if out, err = s.opt.Jobs.Tail(a.ID, s.opt.Chain); err == nil {
			v = map[string]any{"output": out}
		}
	case "job_kill":
		if err = s.opt.Jobs.Kill(a.ID); err == nil {
			v = map[string]any{"killed": a.ID}
		}
	default:
		var all []JobStatus
		if all, err = s.opt.Jobs.List(); err == nil {
			if all == nil {
				all = []JobStatus{}
			}
			v = map[string]any{"jobs": all}
		}
	}
	if err != nil {
		return map[string]any{"error": err.Error()}, true, true
	}
	return v, false, true
}
