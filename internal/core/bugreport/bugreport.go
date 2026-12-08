// Package bugreport builds the redacted archive of `aval bugreport`. It
// holds no collection logic: the caller hands over named members and this
// package refuses any name off its allow-list, anonymises, redacts and scans.
package bugreport

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	mask      = "[REDACTED]"
	relayMask = "[redacted]" // what internal/relay.Redact writes
)

var (
	// ErrNotAllowed means a member name is not on the allow-list.
	ErrNotAllowed = errors.New("bugreport: member is not on the allow-list")
	// ErrSecretLeft means a secret or a personal path survived redaction.
	ErrSecretLeft = errors.New("bugreport: a secret survived redaction")
)

// allowed is the whole archive: a member named anything else is refused, so a
// transcript, ~/.claude.json, a credentials file, memory or the private
// overlay cannot get in by construction.
var allowed = []string{
	"version.txt", "doctor.json", "deps.json", "managed-files.txt", "unavailable.txt",
	"logs/guard-last-deny.txt", "logs/relay-metrics.jsonl",
}

// Member is one file of the archive.
type Member struct {
	Name string
	Data []byte
}

// Options configure Build.
type Options struct {
	Home, User string
	// Redact masks credential shapes; the caller injects the one aval already
	// owns, because core cannot import it. It must write "[redacted]".
	Redact func(string) string
}

// Report is the redacted content, ready to preview or write.
type Report struct {
	Members    []Member
	Redactions int
}

// secretShapes are the shapes this package masks on top of Options.Redact:
// an Authorization header and a name=value pair whose name says it is secret.
var secretShapes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(authorization["']?\s*[:=]\s*["']?(?:(?:bearer|basic|token)\s+)?)([^\s"',;}]+)`),
	regexp.MustCompile(`(?i)(\b[\w.-]*(?:token|secret|passw(?:or)?d|api[-_]?key|private[-_]?key|credential)[\w.-]*"?\s*[:=]\s*"?)([^\s"',;}]+)`),
}

// maskShapes replaces every secret value not yet masked and counts them.
func maskShapes(s string) (string, int) {
	n := 0
	for _, re := range secretShapes {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			sub := re.FindStringSubmatch(m)
			if sub[2] == mask {
				return m
			}
			n++
			return sub[1] + mask
		})
	}
	return s, n
}

// Build allow-lists, anonymises, redacts and scans every member. Any secret or
// personal path still present at the end aborts the whole report.
func Build(members []Member, opt Options) (Report, error) {
	var rep Report
	var userRe *regexp.Regexp
	if opt.User != "" {
		userRe = regexp.MustCompile(`\b` + regexp.QuoteMeta(opt.User) + `\b`)
	}
	for _, m := range members {
		if !slices.Contains(allowed, m.Name) {
			return Report{}, fmt.Errorf("%w: %q", ErrNotAllowed, m.Name)
		}
		s, n := maskShapes(string(m.Data))
		rep.Redactions += n
		if opt.Redact != nil {
			s = opt.Redact(s)
			rep.Redactions += strings.Count(s, relayMask)
			s = strings.ReplaceAll(s, relayMask, mask)
		}
		if len(opt.Home) > 1 {
			rep.Redactions += strings.Count(s, opt.Home)
			s = strings.ReplaceAll(s, opt.Home, "~")
		}
		if userRe != nil {
			rep.Redactions += len(userRe.FindAllStringIndex(s, -1))
			s = userRe.ReplaceAllString(s, "<user>")
		}
		if leaks(s, opt) {
			return Report{}, fmt.Errorf("%w: %s", ErrSecretLeft, m.Name)
		}
		rep.Members = append(rep.Members, Member{Name: m.Name, Data: []byte(s)})
	}
	slices.SortFunc(rep.Members, func(a, b Member) int { return strings.Compare(a.Name, b.Name) })
	return rep, nil
}

// leaks is the final scan of one redacted member.
func leaks(s string, opt Options) bool {
	if _, n := maskShapes(s); n > 0 {
		return true
	}
	if len(opt.Home) > 1 && strings.Contains(s, opt.Home) {
		return true
	}
	return opt.Redact != nil && strings.ReplaceAll(opt.Redact(s), relayMask, mask) != s
}

// WriteTar writes the report as a tar.gz with a fixed modification time.
func (r Report) WriteTar(w io.Writer, mtime time.Time) error {
	zw := gzip.NewWriter(w)
	tw := tar.NewWriter(zw)
	for _, m := range r.Members {
		h := &tar.Header{Name: m.Name, Mode: 0o600, Size: int64(len(m.Data)), ModTime: mtime}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := tw.Write(m.Data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return zw.Close()
}
