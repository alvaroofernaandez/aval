package secrets

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
)

// DokployTarget is where `aval secrets push dokploy` last pushed a project:
// the server URL, never with userinfo, and the app id. It holds no secret.
type DokployTarget struct {
	URL string `json:"url"`
	App string `json:"app"`
}

func dokployTargetPath(root string) string { return filepath.Join(root, ".aval", "dokploy.target") }

// LoadDokployTarget reads the project's target; a missing file is an
// fs.ErrNotExist error, an incomplete one an error too.
func LoadDokployTarget(root string) (DokployTarget, error) {
	var t DokployTarget
	b, err := os.ReadFile(dokployTargetPath(root))
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return DokployTarget{}, err
	}
	if t.URL == "" || t.App == "" {
		return DokployTarget{}, os.ErrNotExist
	}
	return t, nil
}

// SaveDokployTarget records the target under root/.aval, dropping any
// user:password from the URL first.
func SaveDokployTarget(root string, t DokployTarget) error {
	if u, err := url.Parse(t.URL); err == nil {
		u.User = nil
		t.URL = u.String()
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dokployTargetPath(root)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dokployTargetPath(root), append(b, '\n'), 0o644)
}
