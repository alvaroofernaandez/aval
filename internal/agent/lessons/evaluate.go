package lessons

import (
	"bytes"
	"encoding/json"
	"errors"
)

// Evaluation errors.
var (
	ErrBadPayload = errors.New("lessons: payload is not a PreToolUse payload")
	ErrNoPositive = errors.New("lessons: no payload fires the lesson")
	ErrNoNegative = errors.New("lessons: every payload fires the lesson")
)

// Result is what one payload did to a lesson.
type Result struct {
	Target string // the file path or command evaluated
	Fired  bool
}

// Test evaluates raw, one PreToolUse payload or an array of them, against l
// with the same Matches the hook uses. The results come back with ErrNoPositive
// or ErrNoNegative when the set does not prove both sides: a lesson that never
// fires is dead, one that always fires is noise.
func Test(l Lesson, raw []byte) ([]Result, error) {
	raw = bytes.TrimSpace(raw)
	var ps []payload
	if len(raw) > 0 && raw[0] == '[' {
		if json.Unmarshal(raw, &ps) != nil {
			return nil, ErrBadPayload
		}
	} else {
		var p payload
		if json.Unmarshal(raw, &p) != nil {
			return nil, ErrBadPayload
		}
		ps = []payload{p}
	}
	if len(ps) == 0 {
		return nil, ErrBadPayload
	}
	res := make([]Result, len(ps))
	fired := 0
	for i, p := range ps {
		path, cmd := p.target(), p.ToolInput.Command
		if path == "" && cmd == "" {
			return nil, ErrBadPayload
		}
		res[i] = Result{Target: path, Fired: l.Matches(path, cmd)}
		if path == "" {
			res[i].Target = cmd
		}
		if res[i].Fired {
			fired++
		}
	}
	var errs []error
	if fired == 0 {
		errs = append(errs, ErrNoPositive)
	}
	if fired == len(res) {
		errs = append(errs, ErrNoNegative)
	}
	return res, errors.Join(errs...)
}
