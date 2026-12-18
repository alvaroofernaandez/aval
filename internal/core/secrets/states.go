package secrets

import "slices"

// The states of a manifest entry: requested with no value yet, in the
// keychain, or not in the keychain. A keychain name no entry names has no
// state: the keychain is shared by every project.
const (
	StatePending = "pending"
	StateStored  = "stored"
	StateMissing = "missing"
)

// Status is one secret's state; Reason is the Pending text of a pending one.
type Status struct{ Name, Var, Env, State, Reason string }

// States is every manifest entry with its state against the keychain names,
// in manifest order.
func States(es []Entry, names []string) []Status {
	out := make([]Status, 0, len(es))
	for _, e := range es {
		out = append(out, Status{Name: e.Name, Var: e.Var, Env: e.Env, State: StateOf(e, names), Reason: e.Pending})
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
