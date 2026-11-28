package skills

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const overridesKey = "skillOverrides"

// SetOff switches the skill name off (off true) or back on in the settings
// file at path, touching only skillOverrides. Back on removes the entry, and
// the key itself once it is empty. It reports whether the file changed; the
// previous bytes are kept in path+".aval-skills.bak" and the new file replaces
// the old one in a single rename. A symlinked settings file is written
// through the link.
func SetOff(path, name string, off bool) (bool, error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	raw, err := os.ReadFile(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return false, err
	}
	settings := map[string]any{}
	if !missing {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return false, fmt.Errorf("%s is not valid JSON: %w", path, err)
		}
		if settings == nil {
			settings = map[string]any{}
		}
	}
	ov, _ := settings[overridesKey].(map[string]any)
	if ov == nil {
		ov = map[string]any{}
	}
	cur, has := ov[name]
	switch {
	case off && cur == "off":
		return false, nil
	case !off && !has:
		return false, nil
	case off:
		ov[name] = "off"
	default:
		delete(ov, name)
	}
	if len(ov) == 0 {
		delete(settings, overridesKey)
	} else {
		settings[overridesKey] = ov
	}
	return true, write(path, raw, settings)
}

func write(path string, previous []byte, settings map[string]any) error {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if previous != nil {
		if err := os.WriteFile(path+".aval-skills.bak", previous, 0o600); err != nil {
			return fmt.Errorf("backup of %s: %w", path, err)
		}
	}
	tmp := path + ".aval-skills.tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
