package update

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/backup"
	"github.com/alvaroofernaandez/aval/internal/release"
)

// Channel is where an update comes from.
type Channel string

const (
	// Stable is the highest semantic v* tag, pre-releases excluded. Its
	// binary is the verified release archive.
	Stable Channel = "stable"
	// Main is the head of the main branch. A release publishes no binary for
	// it, so it follows the source checkout (see Pull).
	Main Channel = "main"
)

var (
	// ErrUnknownChannel is a --channel value that is neither stable nor main.
	ErrUnknownChannel = errors.New("update: unknown channel")
	// ErrNoStableRelease is a tag list with no stable semantic tag in it.
	ErrNoStableRelease = errors.New("update: no stable release found")
	// ErrOffline is a release lookup that never reached the network.
	ErrOffline = errors.New("update: cannot reach the release server")
)

// CheckBudget bounds a --check on a normal network.
const CheckBudget = 2 * time.Second

// Releases is the release server: tags, the head of a branch and the assets
// of a release. It is a seam so no test touches the network.
type Releases interface {
	Tags(ctx context.Context) ([]string, error)
	Head(ctx context.Context, branch string) (string, error)
	Download(ctx context.Context, tag, name string) ([]byte, error)
}

// Current is the running build.
type Current struct {
	Version string // "0.6.0", or "dev"
	Commit  string // short SHA
}

// Target is what a channel resolves to.
type Target struct {
	Channel Channel
	Tag     string // stable: "v0.7.0"
	Version string // stable: "0.7.0"
	Commit  string // main: the head SHA
	Newer   bool   // strictly newer than the running build
}

// Engine runs updates. Every collaborator is a seam.
type Engine struct {
	Releases Releases
	Attest   Attestor
	FS       FS
	Exe      string // the binary an update replaces
	Store    *backup.Store
	// Doctor is the post-check run on the new binary; an error restores.
	Doctor    func(ctx context.Context, exe string) error
	StatePath string // where the previous version is recorded
	Current   Current
	GOOS      string // the archive to fetch; empty means the running platform
	GOARCH    string
	Now       func() time.Time
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// ParseChannel reads a --channel value; empty means stable.
func ParseChannel(s string) (Channel, error) {
	switch Channel(s) {
	case "", Stable:
		return Stable, nil
	case Main:
		return Main, nil
	}
	return "", fmt.Errorf("%w %q (stable or main)", ErrUnknownChannel, s)
}

// Check resolves a channel and says whether it is newer than the running
// build. It writes nothing and never retries: offline is one clear error.
func (e *Engine) Check(ctx context.Context, ch Channel) (Target, error) {
	ctx, cancel := context.WithDeadline(ctx, e.now().Add(CheckBudget))
	defer cancel()
	return e.resolve(ctx, ch)
}

func (e *Engine) resolve(ctx context.Context, ch Channel) (Target, error) {
	t := Target{Channel: ch}
	switch ch {
	case Stable:
		tags, err := e.Releases.Tags(ctx)
		if err != nil {
			return t, lookupErr(err)
		}
		v, ok := highestStable(tags)
		if !ok {
			return t, ErrNoStableRelease
		}
		t.Tag, t.Version = v.Tag(), v.String()
		cur, err := release.Parse(e.Current.Version)
		t.Newer = err != nil || v.Compare(cur) > 0 // a dev build is behind every release
	case Main:
		head, err := e.Releases.Head(ctx, "main")
		if err != nil {
			return t, lookupErr(err)
		}
		t.Commit = head
		t.Newer = e.Current.Commit == "" || !strings.HasPrefix(head, e.Current.Commit)
	default:
		return t, fmt.Errorf("%w %q", ErrUnknownChannel, ch)
	}
	return t, nil
}

// highestStable is the highest semantic version among v* tags, pre-releases
// and non-semver tags left out.
func highestStable(tags []string) (release.Version, bool) {
	var best release.Version
	found := false
	for _, tag := range tags {
		if !strings.HasPrefix(tag, "v") {
			continue
		}
		v, err := release.Parse(tag)
		if err != nil || v.IsPre() {
			continue
		}
		if !found || v.Compare(best) > 0 {
			best, found = v, true
		}
	}
	return best, found
}

// lookupErr marks a failure to reach the server as ErrOffline and passes any
// other error (a bad status, a timeout the server caused) through.
func lookupErr(err error) error {
	var netErr net.Error
	var urlErr *url.Error
	if errors.As(err, &netErr) || errors.As(err, &urlErr) {
		return fmt.Errorf("%w: %w", ErrOffline, err)
	}
	return err
}
