package statefs

import (
	"encoding/json"
	"os"
	"time"
)

// Note is the precomputed handoff note of one epoch: the span of a session
// between two relays, named by the mod's session id (issue #71).
type Note struct {
	Epoch    string    `json:"epoch"`
	Text     string    `json:"text"`
	TokensAt int       `json:"tokens_at"` // the context size when the fork was started
	At       time.Time `json:"at"`
}

// PutNote stores n for its epoch, replacing an earlier one of the same epoch.
func (s Store) PutNote(n Note) error {
	path, err := s.path("notes", n.Epoch+".json")
	if err != nil {
		return err
	}
	raw, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return writeAtomic(path, append(raw, '\n'))
}

// ReadNote returns the note of epoch; none, or one that does not parse, is not
// an error: a note is never a prerequisite.
func (s Store) ReadNote(epoch string) (Note, bool) {
	path, err := s.path("notes", epoch+".json")
	if err != nil {
		return Note{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Note{}, false
	}
	var n Note
	if json.Unmarshal(raw, &n) != nil {
		return Note{}, false
	}
	return n, true
}
