package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/backup"
	"github.com/alvaroofernaandez/aval/internal/core/update"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// updateDeps are the seams of the channel path of `aval update`: the release
// server, gh, the file system, the backup store and the doctor.
type updateDeps = update.Engine

// errUpdateUsage is a flag combination `aval update` does not take.
var errUpdateUsage = errors.New("update: bad flags")

type updateArgs struct {
	channel    update.Channel
	explicit   bool // --channel was given
	check      bool
	rollback   bool
	skipAttest bool
}

// legacy is the update that pulls the source checkout and re-applies the
// plan: no flags, or the main channel (a release publishes no binary for it,
// so main follows the checkout).
func (a updateArgs) legacy() bool {
	if a.rollback || a.check || a.skipAttest {
		return false
	}
	return !a.explicit || a.channel == update.Main
}

func parseUpdateArgs(args []string, out io.Writer) (updateArgs, error) {
	fs := newFlagSet("update", out)
	channel := fs.String("channel", "", "stable (highest v* tag) or main (head of main)")
	check := fs.Bool("check", false, "report whether a newer version exists, change nothing")
	rollback := fs.Bool("rollback", false, "return to the version before the last update")
	dry := fs.Bool("dry-run", false, "preview: change nothing")
	skip := fs.Bool("skip-attestation", false, "update without gh attestation verify (the SHA256 check stays on)")
	if err := fs.Parse(args); err != nil {
		return updateArgs{}, fmt.Errorf("%w: %w", errUpdateUsage, err)
	}
	if fs.NArg() > 0 {
		return updateArgs{}, fmt.Errorf("%w: unexpected argument %q", errUpdateUsage, fs.Arg(0))
	}
	ch, err := update.ParseChannel(*channel)
	if err != nil {
		return updateArgs{}, err
	}
	a := updateArgs{channel: ch, explicit: *channel != "", check: *check, rollback: *rollback, skipAttest: *skip}
	if *dry && a.explicit && ch == update.Stable {
		a.check = true // a dry run of a binary update is a check
	}
	if a.rollback && (a.check || a.explicit || a.skipAttest) {
		return a, fmt.Errorf("%w: --rollback takes no other flag", errUpdateUsage)
	}
	return a, nil
}

// runUpdateChannels is `aval update` with --channel, --check, --rollback or
// --skip-attestation, for a binary install: nothing here needs a repository.
func runUpdateChannels(args []string, eng updateDeps, out, errOut io.Writer, tr i18n.Translator) error {
	a, err := parseUpdateArgs(args, errOut)
	if err != nil {
		return localizeErr(tr, err)
	}
	ctx := context.Background()
	cur := i18n.Args{"current": eng.Current.Version}

	switch {
	case a.rollback:
		res, err := eng.Rollback(ctx)
		if err != nil {
			return localizeErr(tr, err)
		}
		fmt.Fprintln(out, tr.T("cli.update.rollback_done", i18n.Args{"version": res.Version}))
		return nil

	case a.check:
		t, err := eng.Check(ctx, a.channel)
		if err != nil {
			return localizeErr(tr, err)
		}
		switch {
		case a.channel == update.Main && t.Newer:
			fmt.Fprintln(out, tr.T("cli.update.check.main", with(cur, "latest", t.Commit)))
		case a.channel == update.Main:
			fmt.Fprintln(out, tr.T("cli.update.check.main_current", cur))
		case t.Newer:
			fmt.Fprintln(out, tr.T("cli.update.check.stable", with(cur, "latest", t.Version)))
		default:
			fmt.Fprintln(out, tr.T("cli.update.check.stable_current", cur))
		}
		return nil
	}

	if a.skipAttest {
		fmt.Fprintln(errOut, tr.T("cli.update.attest_skipped", nil))
	}
	res, err := eng.Apply(ctx, update.Options{Channel: update.Stable, SkipAttestation: a.skipAttest})
	if res.RolledBack {
		fmt.Fprintln(errOut, tr.T("cli.update.restored", nil))
	}
	if err != nil {
		return localizeErr(tr, err)
	}
	if !res.Applied {
		fmt.Fprintln(out, tr.T("cli.update.uptodate", cur))
		return nil
	}
	cur["latest"] = res.Target.Version
	fmt.Fprintln(out, tr.T("cli.update.applied", cur))
	return nil
}

// runUpdateCmd routes `aval update`: the checkout path when no channel flag
// asks for more, the channel path otherwise.
func runUpdateCmd(args []string, home, repoFlag string, c cmdIO, dryRun, forceCopy bool, tr i18n.Translator) error {
	a, err := parseUpdateArgs(args, c.stderr)
	if err != nil {
		return localizeErr(tr, err)
	}
	if a.legacy() {
		repo, err := resolveRepoWith(repoFlag, c.env)
		if err != nil {
			return err
		}
		return runUpdate(repo, home, dryRun, forceCopy, c.stdout, c.stderr, tr)
	}
	eng, err := realUpdateEngine(home, repoFlag, c)
	if err != nil {
		return err
	}
	return runUpdateChannels(args, eng, c.stdout, c.stderr, tr)
}

// with is a copy of args with one more entry.
func with(args i18n.Args, key string, v any) i18n.Args {
	out := i18n.Args{key: v}
	for k, old := range args {
		if k != key {
			out[k] = old
		}
	}
	return out
}

// realUpdateEngine wires the network, gh, the disk and the doctor.
func realUpdateEngine(home, repoFlag string, c cmdIO) (updateDeps, error) {
	exe, err := os.Executable()
	if err != nil {
		return updateDeps{}, err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	repo, _ := resolveRepoWith(repoFlag, c.env)
	b := currentBuild()
	return updateDeps{
		Releases: update.NewGitHub(), Attest: update.NewGHAttestor(), FS: update.NewFS(),
		Exe: exe, Store: backup.NewStore(home),
		StatePath: filepath.Join(home, ".aval-backup", "update.json"),
		Doctor:    execDoctor(repo),
		Current:   update.Current{Version: b.Version, Commit: b.Commit},
	}, nil
}

// execDoctor runs `aval doctor` with the new binary. Without a repository
// doctor has nothing to inspect, so the new binary only has to start.
func execDoctor(repo string) func(ctx context.Context, exe string) error {
	return func(ctx context.Context, exe string) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		args := []string{"version"}
		if repo != "" {
			args = []string{"--repo", repo, "doctor"}
		}
		if out, err := exec.CommandContext(ctx, exe, args...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s %v: %w: %s", exe, args, err, out)
		}
		return nil
	}
}
