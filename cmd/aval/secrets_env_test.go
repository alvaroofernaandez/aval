package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

const envFlagManifest = "SHARED=shared\ndev: DB=db.dev\nprod: DB=db.prod\nprod: DEPLOY=deploy.prod\n"

func envRig(t *testing.T) *manifestRig {
	r := newManifestRig(t)
	r.writeManifest(t, envFlagManifest)
	for _, n := range []string{"shared", "db.dev", "db.prod", "deploy.prod"} {
		_ = r.store.Set(n, "v-"+n)
	}
	return r
}

func TestSecretsExecEnvInjectsOnlyThatEnvironment(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"exec", "--", "echo"}, []string{"SHARED=v-shared", "DB=v-db.dev"}},
		{[]string{"exec", "--env", "dev", "--", "echo"}, []string{"SHARED=v-shared", "DB=v-db.dev"}},
		{[]string{"exec", "--env", "prod", "--", "echo"}, []string{"SHARED=v-shared", "DB=v-db.prod", "DEPLOY=v-deploy.prod"}},
		{[]string{"exec", "--env=prod", "--", "echo"}, []string{"SHARED=v-shared", "DB=v-db.prod", "DEPLOY=v-deploy.prod"}},
	}
	for _, c := range cases {
		r := envRig(t)
		if err := r.run(c.args...); err != nil {
			t.Fatalf("%v: %v", c.args, err)
		}
		var got []string
		for _, kv := range r.execEnv {
			if k, _, _ := strings.Cut(kv, "="); slices.Contains([]string{"SHARED", "DB", "DEPLOY"}, k) {
				got = append(got, kv)
			}
		}
		slices.Sort(got)
		want := slices.Sorted(slices.Values(c.want))
		if !slices.Equal(got, want) {
			t.Errorf("%v: injected %v, want %v", c.args, got, want)
		}
	}
}

func TestSecretsExecWithoutProdRefusesAProdName(t *testing.T) {
	for _, args := range [][]string{
		{"exec", "deploy.prod", "--", "echo"},
		{"exec", "--", "echo", "{{secret:db.prod}}"},
	} {
		r := envRig(t)
		var ee *secrets.EnvError
		if err := r.run(args...); !errors.As(err, &ee) || r.execEnv != nil {
			t.Errorf("%v: err = %v, exec ran = %v; want *EnvError and no exec", args, err, r.execEnv != nil)
		}
	}
	r := envRig(t)
	if err := r.run("exec", "--env", "prod", "deploy.prod", "--", "echo"); err != nil {
		t.Errorf("prod name with --env prod: %v", err)
	}
}

func TestSecretsExecEnvUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"exec", "--env", "stage", "--", "echo"},
		{"exec", "--env=", "--", "echo"},
		{"exec", "--env", "--", "echo"},
		{"exec", "--env"},
	} {
		r := envRig(t)
		if err := r.run(args...); !isUsage(err) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
}
