package mcpserver

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// capsule renders the capsule of this working tree with cp as its note.
func (s *server) capsule(cp relay.Checkpoint) string {
	var c relay.Capsule
	if s.opt.Facts != nil {
		c = s.opt.Facts()
	}
	c.FirstPrompt = cp.Objective
	if c.FirstPrompt == "" {
		c.FirstPrompt = notStatedFirst
	}
	c.Note = cp.Note()
	for _, j := range s.ledger().Jobs {
		if j.State == relay.JobRunning {
			c.Work = append(c.Work, strings.TrimSpace(j.Kind+" "+j.ID))
		}
	}
	return relay.Render(c, s.opt.Policy.CapsuleTokens)
}

func (s *server) checkpoint(args json.RawMessage) (any, bool) {
	var cp relay.Checkpoint
	if len(args) > 0 {
		if err := json.Unmarshal(args, &cp); err != nil {
			return map[string]any{"error": "invalid arguments"}, true
		}
	}
	epoch, err := s.opt.Handoffs.PutCheckpoint(s.opt.Chain, s.capsule(cp), s.now())
	if err != nil {
		return map[string]any{"error": fmt.Sprintf("checkpoint not saved: %v", err)}, true
	}
	if s.opt.Notify != nil {
		s.opt.Notify(relay.NotifyText(relay.Outcome{Tier: relay.T3, Before: s.reading(0).Tokens}))
	}
	s.chars = 0 // the next chat starts fresh; this one is done
	return map[string]any{"saved": true, "epoch": epoch}, false
}

func (s *server) resume() (any, bool) {
	h, by, found, err := s.opt.Handoffs.AdoptCheckpoint(s.opt.Chain, s.opt.Adopter)
	switch {
	case err != nil:
		return map[string]any{"error": fmt.Sprintf("resume failed: %v", err)}, true
	case !found:
		return map[string]any{"none": true}, false
	case by != "":
		return map[string]any{"none": true, "adopted_by": by}, false
	}
	return map[string]any{"capsule": h.Text, "epoch": h.Epoch}, false
}
