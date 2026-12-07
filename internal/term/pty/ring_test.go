package pty

import "testing"

func TestRingKeepsNewestBytesAndAbsoluteOffsets(t *testing.T) {
	cases := []struct {
		name   string
		size   int
		writes []string
		from   int64
		want   string
	}{
		{"fits", 8, []string{"abc", "de"}, 0, "abcde"},
		{"from an offset", 8, []string{"abc", "de"}, 3, "de"},
		{"at the end", 8, []string{"abc"}, 3, ""},
		{"overflow keeps the newest", 4, []string{"abc", "defg"}, 0, "defg"},
		{"one write larger than the ring", 4, []string{"abcdefghij"}, 0, "ghij"},
		{"offset inside after overflow", 4, []string{"abcdef"}, 4, "ef"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRing(c.size)
			var n int64
			for _, w := range c.writes {
				r.Write([]byte(w))
				n += int64(len(w))
			}
			got, next := r.Since(c.from)
			if string(got) != c.want || next != n {
				t.Fatalf("Since(%d) = %q, %d; want %q, %d", c.from, got, next, c.want, n)
			}
		})
	}
}
