//go:build unix

package main

import (
	"encoding/json"
	"os"

	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// coreHub is the sources of core's hub reads, the same reads the CLI makes:
// `aval guard`, `aval secrets list`, `aval relay status --json` and
// `aval doctor --json`. store is the keychain, taken at each call.
func coreHub(c cmdIO, home string, store func() secrets.Store) api.Hub {
	return api.Hub{
		GuardLevels: func(cwd string) []api.GuardRule {
			o := guard.RunOptions{Home: home, Getenv: c.env, ReadFile: os.ReadFile, Exists: exists}
			var out []api.GuardRule
			for _, l := range guard.Levels(cwd, o) {
				out = append(out, api.GuardRule{Rule: l.Rule, Level: l.Level, Layer: l.Layer})
			}
			return out
		},
		SecretNames: func() ([]string, error) { return store().List() },
		RelayStatus: func() (json.RawMessage, error) {
			st, err := readRelayStatus(c)
			if err != nil {
				return nil, err
			}
			return json.Marshal(st)
		},
		Doctor: func() ([]doctor.Result, error) {
			repo, err := resolveRepoWith("", c.env)
			if err != nil {
				return nil, err
			}
			return doctor.Run(doctorOptions(repo, home)), nil
		},
	}
}
