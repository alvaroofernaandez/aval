//go:build unix

package main

import (
	"strings"
	"testing"
)

func TestCtlConformanceExitCodes(t *testing.T) {
	env := map[string]string{"HOME": t.TempDir(), "AVAL_LANG": "en"}
	cases := []struct {
		args []string
		code int
		out  string // a substring of stdout
	}{
		{[]string{"ctl", "conformance", "true"}, 2, ""},                                                  // the protocol must be pinned
		{[]string{"ctl", "conformance", "--protocol", "1"}, 2, ""},                                       // and a client given
		{[]string{"ctl", "conformance", "--protocol", "99", "true"}, 1, ""},                              // no such suite
		{[]string{"ctl", "conformance", "--protocol", "1", "true"}, 1, "FAIL handshake-version-refused"}, // a client that never connects
	}
	for _, c := range cases {
		r := runIn(t, env, "", c.args...)
		if r.code != c.code || !strings.Contains(r.stdout, c.out) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want exit %d, stdout with %q", c.args, r.code, r.stdout, r.stderr, c.code, c.out)
		}
	}
}
