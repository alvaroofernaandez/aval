package main

import (
	"fmt"
	"io"

	"github.com/alvaroofernaandez/aval/internal/core/platform"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// printInstallStyle says how files will land and, on Windows without symlinks,
// why they are managed copies and how to get links. It ends with a blank line.
func printInstallStyle(w io.Writer, tr i18n.Translator, pf platform.Platform, symlinks bool) {
	if symlinks {
		fmt.Fprintln(w, tr.T("cli.install.style.symlinks", nil))
	} else {
		fmt.Fprintln(w, tr.T("cli.install.style.copy", nil))
		if pf.OS == "windows" {
			fmt.Fprintln(w, tr.T("cli.install.warn.copies", nil))
		}
	}
	fmt.Fprintln(w)
}
