package secrets

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Use is one `aval secrets exec` run as the usage log keeps it: secret names,
// never a value, never the command line.
type Use struct {
	Time    time.Time `json:"time"`
	Session string    `json:"session,omitempty"`
	Command string    `json:"command"` // the base name of argv[0], before expansion
	Names   []string  `json:"names"`
}

// AppendUse adds u to the log at path as one JSON line, in UTC to the second
// (RFC 3339). The file is 0600 and its folder is created 0700.
func AppendUse(path string, u Use) error {
	u.Time = u.Time.UTC().Truncate(time.Second)
	b, err := json.Marshal(u)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if runtime.GOOS != "windows" { // a log left wider than 0600 is tightened
		err = f.Chmod(0o600)
	}
	if err == nil {
		_, err = f.Write(append(b, '\n'))
	}
	return errors.Join(err, f.Close())
}

// ReadUses returns the last limit entries of the log at path, oldest first. A
// missing log has none; a line that does not parse is skipped.
func ReadUses(path string, limit int) ([]Use, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var us []Use
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var u Use
		if json.Unmarshal(sc.Bytes(), &u) == nil {
			us = append(us, u)
		}
	}
	if len(us) > limit {
		us = us[len(us)-limit:]
	}
	return us, sc.Err()
}
