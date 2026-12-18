package client

import (
	"errors"
	"testing"
)

func TestCheckServerRefusesAnotherUserAndFailsClosed(t *testing.T) {
	sid := func(s string, err error) func() (string, error) { return func() (string, error) { return s, err } }
	boom := errors.New("token unreadable")
	cases := []struct {
		name         string
		server, self func() (string, error)
		want         error
	}{
		{"same user", sid("S-1-5-21-1", nil), sid("S-1-5-21-1", nil), nil},
		{"another user", sid("S-1-5-21-2", nil), sid("S-1-5-21-1", nil), ErrForeignServer},
		{"server unreadable", sid("", boom), sid("S-1-5-21-1", nil), boom},
		{"self unreadable", sid("S-1-5-21-1", nil), sid("", boom), boom},
	}
	for _, c := range cases {
		if err := checkServer(c.server, c.self); !errors.Is(err, c.want) || (c.want == nil) != (err == nil) {
			t.Errorf("%s: checkServer = %v, want %v", c.name, err, c.want)
		}
	}
}
