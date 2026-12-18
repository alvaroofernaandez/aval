package secrets

import "slices"

// The states of a secret: requested with no value yet, in the keychain, named
// by the manifest but not in the keychain, or in the keychain with no entry.
const (
	StatePending = "pending"
	StateStored  = "stored"
	StateMissing = "missing"
	StateUnused  = "unused"
)

// Status is one secret's state; Reason is the Pending text of a pending one.
type Status struct{ Name, Var, Env, State, Reason string }

// States is every manifest entry with its state against the keychain names,
// in manifest order, then the keychain names no entry names, sorted.
func States(es []Entry, names []string) []Status {
	out := make([]Status, 0, len(es))
	named := map[string]bool{}
	for _, e := range es {
		named[e.Name] = true
		out = append(out, Status{Name: e.Name, Var: e.Var, Env: e.Env, State: StateOf(e, names), Reason: e.Pending})
	}
	for _, n := range slices.Sorted(slices.Values(names)) {
		if !named[n] {
			out = append(out, Status{Name: n, State: StateUnused})
		}
	}
	return out
}

// StateOf is an entry's state against the keychain names: pending, stored or missing.
func StateOf(e Entry, names []string) string {
	switch {
	case e.Pending != "":
		return StatePending
	case slices.Contains(names, e.Name):
		return StateStored
	}
	return StateMissing
}
