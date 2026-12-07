package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

func TestSecretsGenStoresARandomValueAndPrintsNone(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int
	}{{[]string{"gen", "API_KEY", "--length", "24"}, 24}, {[]string{"gen", "API_KEY"}, 32}} {
		r := newManifestRig(t)
		r.writeManifest(t, "API_KEY=API_KEY # pending: the deploy needs it\n")
		if err := r.run(c.args...); err != nil {
			t.Fatal(err)
		}
		v, err := r.store.Get("API_KEY")
		if err != nil || len(v) != c.want || strings.Trim(v, secrets.GenAlphabet) != "" {
			t.Errorf("%v: stored %d chars, alphabet only = %v, %v; want %d", c.args, len(v), strings.Trim(v, secrets.GenAlphabet) == "", err, c.want)
		}
		if r.out.Len()+r.errb.Len() != 0 {
			t.Errorf("%v: printed %d bytes, want none", c.args, r.out.Len()+r.errb.Len())
		}
		if es, _ := secrets.LoadManifest(r.root); !slices.Equal(es, []secrets.Entry{{Var: "API_KEY", Name: "API_KEY"}}) {
			t.Errorf("%v: manifest = %v, want the entry without its pending mark", c.args, es)
		}
	}
}

func TestSecretsGenUsageErrors(t *testing.T) {
	for _, args := range [][]string{{"gen"}, {"gen", "bad name"}, {"gen", "A", "--length"}, {"gen", "A", "--length", "15"}, {"gen", "A", "--length", "4097"}, {"gen", "A", "--length", "x"}, {"gen", "A", "24"}} {
		r := newManifestRig(t)
		var u *usageError
		if err := r.run(args...); !errors.As(err, &u) {
			t.Errorf("%q: err = %v, want a usage error", args, err)
		}
		if names, _ := r.store.List(); len(names) != 0 {
			t.Errorf("%q: stored %d values, want none", args, len(names))
		}
	}
}

// fakeChild writes stdout and stderr like a command and exits with err.
func fakeChild(stdout, stderr string, err error) func(string, []string, []string, io.Reader, io.Writer, io.Writer) error {
	return func(_ string, _, _ []string, _ io.Reader, out, errw io.Writer) error {
		fmt.Fprint(out, stdout)
		fmt.Fprint(errw, stderr)
		return err
	}
}

func TestSecretsCaptureStoresStdoutAndNeverPrintsIt(t *testing.T) {
	r := newManifestRig(t)
	r.writeManifest(t, "T=tok # pending: ci\n")
	r.spawn = fakeChild(sentinel+"\n", "warning: rotated\n", nil)
	if err := r.run("capture", "tok", "--", "echo"); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.store.Get("tok"); v != sentinel {
		t.Errorf("stored %d bytes, want the %d of stdout without its newline", len(v), len(sentinel))
	}
	if r.out.Len() != 0 || strings.Contains(r.errb.String(), sentinel) {
		t.Errorf("the value reached the terminal: stdout %d bytes, in stderr = %v", r.out.Len(), strings.Contains(r.errb.String(), sentinel))
	}
	if r.errb.String() != "warning: rotated\n" {
		t.Errorf("stderr passed through = %v, want the child's stderr", r.errb.String() == "warning: rotated\n")
	}
	if es, _ := secrets.LoadManifest(r.root); !slices.Equal(es, []secrets.Entry{{Var: "T", Name: "tok"}}) {
		t.Errorf("manifest = %v, want the entry without its pending mark", es)
	}
}

func TestSecretsCaptureStoresNothingOnFailure(t *testing.T) {
	cases := []struct {
		name  string
		child func(string, []string, []string, io.Reader, io.Writer, io.Writer) error
		want  error
	}{
		{"the command fails", fakeChild(sentinel, "", exitCode(3)), exitCode(3)},
		{"the output is over 1 MiB", fakeChild(strings.Repeat("x", 1<<20+1), "", nil), errCaptureTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newManifestRig(t)
			r.spawn = c.child
			if err := r.run("capture", "tok", "--", "echo"); !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
			if names, _ := r.store.List(); len(names) != 0 {
				t.Errorf("stored %d values, want none", len(names))
			}
			if es, _ := secrets.LoadManifest(r.root); len(es) != 0 {
				t.Errorf("manifest has %d entries, want none", len(es))
			}
		})
	}
	for _, args := range [][]string{{"capture", "tok"}, {"capture", "tok", "--"}, {"capture", "--", "echo"}, {"capture", "bad name", "--", "echo"}} {
		var u *usageError
		if err := newManifestRig(t).run(args...); !errors.As(err, &u) {
			t.Errorf("%q: err = %v, want a usage error", args, err)
		}
	}
}
