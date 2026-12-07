package secrets

import (
	"bytes"
	"io"
	"regexp"
	"slices"
	"strings"
)

// MinScrubLen is the shortest value a scrubber redacts. A 1-3 byte value
// ("1", "on") would blank unrelated output and say nothing about the secret.
const MinScrubLen = 4

// Value is one injected secret: the NAME that replaces it in output, and the
// value to find.
type Value struct{ Name, Value string }

type needle struct{ val, repl []byte }

type scrubber struct {
	w       io.Writer
	needles []needle // longest first
	tail    []byte   // a possible start of a match, held until the next write
}

// NewScrubber returns a writer that replaces every exact occurrence of a value
// with [secret:NAME] before it reaches w. Values shorter than MinScrubLen are
// ignored; the longest value wins where two overlap. A value split across
// writes is still found: the bytes that could start a match wait for the next
// write, and Close flushes them.
func NewScrubber(w io.Writer, vs []Value) io.WriteCloser {
	s := &scrubber{w: w}
	for _, v := range vs {
		if len(v.Value) >= MinScrubLen {
			s.needles = append(s.needles, needle{[]byte(v.Value), []byte("[secret:" + v.Name + "]")})
		}
	}
	slices.SortStableFunc(s.needles, func(a, b needle) int { return len(b.val) - len(a.val) })
	return s
}

func (s *scrubber) Write(p []byte) (int, error) {
	if len(s.needles) == 0 {
		return s.w.Write(p)
	}
	if err := s.scan(append(s.tail, p...), false); err != nil {
		return 0, err
	}
	return len(p), nil
}

// scan writes buf, redacted. Unless final, a trailing run that could still
// grow into a value is kept in s.tail.
func (s *scrubber) scan(buf []byte, final bool) error {
	s.tail = nil
	var out []byte
	for i := 0; i < len(buf); {
		n, held := s.match(buf[i:])
		if held && !final {
			s.tail = bytes.Clone(buf[i:])
			break
		}
		if n == nil {
			out = append(out, buf[i])
			i++
			continue
		}
		out = append(out, n.repl...)
		i += len(n.val)
	}
	if len(out) == 0 {
		return nil
	}
	_, err := s.w.Write(out)
	return err
}

// match looks at b, the input left. It returns the longest value b starts
// with, and whether a longer value has b as a proper prefix: more bytes could
// still complete that one.
func (s *scrubber) match(b []byte) (n *needle, held bool) {
	for i := range s.needles {
		v := &s.needles[i]
		if bytes.HasPrefix(b, v.val) {
			return v, held
		}
		if len(b) < len(v.val) && bytes.HasPrefix(v.val, b) {
			held = true
		}
	}
	return nil, held
}

func (s *scrubber) Close() error {
	if len(s.tail) == 0 {
		return nil
	}
	return s.scan(s.tail, true)
}

// Injected returns the secrets a child receives, the InjectedNames, with the
// value read from s.
func Injected(s Store, names, argv []string) ([]Value, error) {
	ns := InjectedNames(names, argv)
	vs := make([]Value, 0, len(ns))
	for _, n := range ns {
		v, err := s.Get(n)
		if err != nil {
			return nil, err
		}
		vs = append(vs, Value{n, v})
	}
	return vs, nil
}

// InjectedNames is the sorted, unique NAME of every entry of names (NAME or
// VAR=NAME) and of every {{secret:NAME}} or {{secret-file:NAME}} placeholder
// of argv.
func InjectedNames(names, argv []string) []string {
	var ns []string
	for _, n := range names {
		if _, secret, ok := strings.Cut(n, "="); ok {
			n = secret
		}
		ns = append(ns, n)
	}
	for _, a := range argv {
		for _, re := range []*regexp.Regexp{placeholder, filePlaceholder} {
			for _, m := range re.FindAllStringSubmatch(a, -1) {
				ns = append(ns, m[1])
			}
		}
	}
	slices.Sort(ns)
	return slices.Compact(ns)
}
