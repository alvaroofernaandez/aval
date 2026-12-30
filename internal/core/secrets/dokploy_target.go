package secrets

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// DokployTarget is where `aval secrets push dokploy` last pushed a project:
// the server as scheme://host/path only, the app id and when, in UTC. It
// holds no secret. Pushed is nil for a target recorded before it was kept.
type DokployTarget struct {
	URL    string     `json:"url"`
	App    string     `json:"app"`
	Pushed *time.Time `json:"pushed,omitempty"`
}

// ErrBadTargetURL is a push URL that does not parse: nothing is recorded.
var ErrBadTargetURL = errors.New("dokploy target URL does not parse: not recorded")

// LoadDokployTarget reads the target recorded for the repository at root in
// file, a private file of the person, never one in the repository: a cloned
// repo must not choose where the keychain values go. Missing is fs.ErrNotExist.
func LoadDokployTarget(file, root string) (DokployTarget, error) {
	all, err := readTargets(file)
	if err != nil {
		return DokployTarget{}, err
	}
	t, ok := all[root]
	if !ok || t.URL == "" || t.App == "" {
		return DokployTarget{}, fs.ErrNotExist
	}
	return t, nil
}

// SaveDokployTarget records t for root in file, keeping the other roots.
func SaveDokployTarget(file, root string, t DokployTarget) error {
	u, err := url.Parse(t.URL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ErrBadTargetURL
	}
	t.URL = (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path}).String()
	all, err := readTargets(file)
	if errors.Is(err, fs.ErrNotExist) {
		all, err = map[string]DokployTarget{}, nil
	}
	if err != nil {
		return err
	}
	all[root] = t
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, append(b, '\n'), 0o600)
}

func readTargets(file string) (map[string]DokployTarget, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	all := map[string]DokployTarget{}
	return all, json.Unmarshal(b, &all)
}
