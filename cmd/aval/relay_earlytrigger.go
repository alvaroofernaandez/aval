package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/alvaroofernaandez/aval/internal/core/txsync"
	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/runtime/hookdialect"
)

// relayEarlyTrigger sets (on) or removes (off) the early-trigger limit of each
// runtime that has one and is installed under home. The limit is the relay's
// hard threshold for the runtime's default window, so the runtime compacts
// where the relay would; the window is not known before a session starts.
func relayEarlyTrigger(on bool, home string, p relay.Policy) error {
	return eachEarlyTrigger(home, p, func(hookdialect.Dialect, []byte) bool { return on })
}

// syncEarlyTrigger is relayEarlyTrigger for `aval sync`: the relay is on for a
// runtime while its hook entries are in its hook config.
func syncEarlyTrigger(home string, p relay.Policy) error {
	return eachEarlyTrigger(home, p, hookdialect.Dialect.Installed)
}

// eachEarlyTrigger applies isOn(dialect, hook config) to every installed
// runtime that has an early trigger.
func eachEarlyTrigger(home string, p relay.Policy, isOn func(hookdialect.Dialect, []byte) bool) error {
	var names []string
	for n, d := range hookdialect.All {
		if d.EarlyTrigger && d.Config.Limit != "" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var errs []error
	for _, n := range names {
		d := hookdialect.All[n]
		dir := filepath.Join(home, filepath.FromSlash(d.Config.Dir))
		if !isDir(dir) {
			continue
		}
		hooks, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(d.Config.File)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("relay: %s early trigger: %w", n, err))
			continue
		}
		if err := setEarlyTrigger(d, isOn(d, hooks), filepath.Join(dir, d.Config.Limit), p); err != nil {
			errs = append(errs, fmt.Errorf("relay: %s early trigger: %w", n, err))
		}
	}
	return errors.Join(errs...)
}

// setEarlyTrigger writes or removes aval's limit line in the runtime's config.
// A key the user wrote is never touched; the doctor reports it.
func setEarlyTrigger(d hookdialect.Dialect, on bool, path string, p relay.Policy) error {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var next []byte
	if on {
		next, _ = d.SetLimit(old, p.Hard(d.Window))
	} else {
		next = d.ClearLimit(old)
	}
	switch {
	case bytes.Equal(next, old):
		return nil
	case len(bytes.TrimSpace(next)) == 0:
		return os.Remove(path)
	}
	return writeAtomic(path, next)
}

// runSyncTx is txsync.Run plus the early trigger of the runtimes whose relay
// is on, so a sync keeps the limit that `aval relay enable` wrote. A dry run, a
// rolled back run and a failed one write nothing.
func runSyncTx(opt txsync.Options) (*txsync.Outcome, error) {
	out, err := txsync.Run(opt)
	if err != nil || opt.DryRun || out == nil || out.RolledBack {
		return out, err
	}
	return out, syncEarlyTrigger(opt.Home, relayPolicy(os.Getenv))
}
