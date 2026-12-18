package api

import (
	"encoding/json"

	"github.com/alvaroofernaandez/aval/internal/core/doctor"
)

// Hub holds the sources of the hub's read-only methods; cmd/aval wires them,
// because this package may not import internal/agent/*. A nil source answers
// an empty result. None writes: guard levels, secret values and releases stay
// CLI-only.
type Hub struct {
	// GuardLevels is every guard rule's level read from the directory cwd as
	// the hook reads it; cwd "" reads the global layers only.
	GuardLevels func(cwd string) []GuardRule
	// SecretNames lists the stored secret names, never a value.
	SecretNames func() ([]string, error)
	// RelayStatus is the object `aval relay status --json` prints.
	RelayStatus func() (json.RawMessage, error)
	// Doctor is `aval doctor --json` without --fix or --security; its error is
	// one the checks could not start with, such as no aval repository.
	Doctor func() ([]doctor.Result, error)
}

// GuardLevelsParams asks guard.levels for the levels seen from Cwd, an
// absolute directory; empty means the global layers only.
type GuardLevelsParams struct {
	Cwd string `json:"cwd,omitempty"`
}

// GuardRule is one rule's level (deny, ask or allow) and the layer that set
// it (built-in, global or project).
type GuardRule struct {
	Rule  string `json:"rule"`
	Level string `json:"level"`
	Layer string `json:"layer"`
}

// GuardLevels is the guard.levels result.
type GuardLevels struct {
	Rules []GuardRule `json:"rules"`
}

// SecretNames is the secrets.ls result: names only, sorted.
type SecretNames struct {
	Names []string `json:"names"`
}
