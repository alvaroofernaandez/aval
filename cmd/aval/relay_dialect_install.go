package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/alvaroofernaandez/aval/internal/relay/runtime/hookdialect"
)

// relayDialectConfig installs (on) or removes (off) the hook entries of every
// command-hook runtime whose config directory exists under home. The relay is
// opt-in and its hook reads no config, so this is where opt-in is enforced:
// the entries exist only while `aval relay enable` is on. Entries that are not
// aval's are never touched; a file aval created is deleted when it empties. A
// runtime whose config cannot be merged is skipped and reported at the end.
func relayDialectConfig(on bool, home, goos string) error {
	var names []string
	for n, d := range hookdialect.All {
		if d.Config.Layout != hookdialect.LayoutNone {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var errs []error
	for _, n := range names {
		d := hookdialect.All[n]
		if st, err := os.Stat(filepath.Join(home, filepath.FromSlash(d.Config.Dir))); err != nil || !st.IsDir() {
			continue
		}
		if err := installOne(d, on, filepath.Join(home, filepath.FromSlash(d.Config.Dir), filepath.FromSlash(d.Config.File)), goos); err != nil {
			errs = append(errs, fmt.Errorf("relay: %s hooks: %w", n, err))
		}
	}
	return errors.Join(errs...)
}

func installOne(d hookdialect.Dialect, on bool, path, goos string) error {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var next []byte
	if on {
		next, err = d.Merge(old, goos)
	} else {
		if old == nil {
			return nil
		}
		next, err = d.Strip(old)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	switch {
	case next == nil && old != nil:
		return os.Remove(path)
	case next == nil, bytes.Equal(next, old):
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".aval-relay.tmp"
	if err := os.WriteFile(tmp, next, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
