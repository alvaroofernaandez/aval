//go:build unix

package main

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// serveCore is `aval ctl serve`: the core in the foreground until SIGINT or
// SIGTERM, which closes it cleanly (terminals killed, model snapshotted).
func serveCore(dir, sock string, stderr io.Writer, tr i18n.Translator) error {
	s, err := api.Listen(api.Options{StateDir: dir, Socket: sock, Spawn: api.Exec})
	if err != nil {
		return err
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		<-sig
		_ = s.Close()
	}()
	fmt.Fprintln(stderr, tr.T("cli.ctl.serving", i18n.Args{"socket": sock}))
	if err := s.Serve(); err != nil {
		_ = s.Close()
		return err
	}
	return s.Close()
}
