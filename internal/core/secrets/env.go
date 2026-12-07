package secrets

// Envs are the environments a manifest entry may be limited to; exec runs in
// dev unless told otherwise.
var Envs = []string{"dev", "prod"}

// EnvError: the manifest lists the secret only under another environment than
// the one exec runs in. It names the secret, never a value.
type EnvError struct{ Name, Env string }

func (e *EnvError) Error() string {
	return "secret " + e.Name + " is not in the " + e.Env + " environment of the manifest"
}

// ForEnv returns the entries exec injects in env: the unmarked ones and the
// ones of env.
func ForEnv(es []Entry, env string) []Entry {
	var out []Entry
	for _, e := range es {
		if e.Env == "" || e.Env == env {
			out = append(out, e)
		}
	}
	return out
}

// RefuseEnv returns s with Get refusing every name es lists only under
// another environment than env, so a NAME list or a placeholder cannot reach
// it either. A name the manifest does not list is left alone.
func RefuseEnv(s Store, es []Entry, env string) Store {
	r := envStore{Store: s, env: env, ok: map[string]bool{}}
	for _, e := range es {
		r.ok[e.Name] = r.ok[e.Name] || e.Env == "" || e.Env == env
	}
	return r
}

type envStore struct {
	Store
	env string
	ok  map[string]bool
}

func (s envStore) Get(name string) (string, error) {
	if ok, listed := s.ok[name]; listed && !ok {
		return "", &EnvError{Name: name, Env: s.env}
	}
	return s.Store.Get(name)
}
