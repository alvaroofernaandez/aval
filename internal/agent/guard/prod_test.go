package guard

import "testing"

const rProd = "secrets-prod"

func TestSecretsProdRule(t *testing.T) {
	runCases(t, []ruleCase{
		{`aval secrets exec --env prod -- make deploy`, rProd},
		{`aval secrets exec --env=prod -- make deploy`, rProd},
		{`aval secrets exec --env prod DB -- psql`, rProd},
		{`aval secrets exec DB --env prod -- psql`, rProd},
		{`aval --lang es secrets exec --env prod -- make deploy`, rProd},
		{`/usr/local/bin/aval secrets exec --env=prod -- make`, rProd},
		{`sh -c 'aval secrets exec --env prod -- make deploy'`, rProd},
		{`env A=1 aval secrets exec --env prod -- make`, rProd},
		{`aval secrets exec -- make deploy`, ""},
		{`aval secrets exec --env dev -- make deploy`, ""},
		{`aval secrets exec --env=dev -- make deploy`, ""},
		{`aval secrets exec -- deploy --env prod`, ""},
		{`aval secrets exec -- deploy --env=prod`, ""},
		{`aval secrets list --env prod`, ""},
		{`make deploy --env prod`, ""},
	})
}

func TestSecretsProdIsAskByDefault(t *testing.T) {
	if got := DefaultLevel(rProd); got != LevelAsk {
		t.Errorf("DefaultLevel(%s) = %s, want ask", rProd, got)
	}
}

func TestSecretsProdObeysPolicyLevels(t *testing.T) {
	const cmd = "aval secrets exec --env prod -- make deploy"
	cases := []struct{ name, global, proj, want string }{
		{"no policy", "", "", "ask"},
		{"global deny", "level secrets-prod deny\n", "", "deny"},
		{"project deny tightens", "", "level secrets-prod deny\n", "deny"},
		{"project allow cannot relax", "", "level secrets-prod allow\n", "ask"},
		{"a deny elsewhere outranks the ask", "", "", "deny"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{}
			if c.global != "" {
				files[globalPolicy] = c.global
			}
			if c.proj != "" {
				files[projectPolicy] = c.proj
			}
			in := cmd
			if c.name == "a deny elsewhere outranks the ask" {
				in = cmd + " && cat ~/.ssh/id_rsa"
			}
			if got := decision(runHook(payload("Bash", in), polOpts(files))); got != c.want {
				t.Errorf("decision = %s, want %s", got, c.want)
			}
		})
	}
}

// The guard is a hot path: matching a prod exec allocates nothing.
func TestExecsProdAllocatesNothing(t *testing.T) {
	args := []string{"--lang", "es", "secrets", "exec", "DB", "--env=prod", "--", "make"}
	if n := testing.AllocsPerRun(100, func() { _ = execsProd(args) }); n != 0 {
		t.Errorf("execsProd allocates %v times, want 0", n)
	}
}
