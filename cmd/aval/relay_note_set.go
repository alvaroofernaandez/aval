package main

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/alvaroofernaandez/aval/internal/core/config"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

var errNoRelayState = errors.New("relay: no state directory: set HOME or XDG_STATE_HOME")

// relayNoteSet switches the handoff note: relay.note in the user config, the
// file `aval config set` writes, and the relay state the boundary hook reads,
// so the next boundary follows it without a re-enable.
func relayNoteSet(c cmdIO, on bool) (string, error) {
	home, err := userHomeDir(c.env)
	if err != nil {
		return "", err
	}
	path := config.Path(c.env, home, runtime.GOOS)
	if err := config.Set(path, "relay.note", noteWord(on)); err != nil {
		return "", fmt.Errorf("relay: note in %s: %w", path, err)
	}
	store, ok := relayStore(c.env)
	if !ok {
		return "", errNoRelayState
	}
	return noteWord(on), store.SetNote(on)
}

// relayNoteCmd runs `aval relay note on|off`.
func relayNoteCmd(on bool, flags uiFlags, c cmdIO) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	note, err := relayNoteSet(c, on)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(c.stdout, i18n.New(ui.Lang).T(i18n.Key("cli.relay.note"), i18n.Args{"note": note}))
	return err
}

func noteWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
