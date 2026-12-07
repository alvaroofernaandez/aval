//go:build !unix

package main

import (
	"fmt"
	"io"

	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// serveCore needs a unix socket listener; named pipes are not built yet.
func serveCore(_, _ string, _ io.Writer, _ i18n.Translator) error {
	return fmt.Errorf("aval ctl serve is %w: aval core listens on a unix socket", errUnsupported)
}
