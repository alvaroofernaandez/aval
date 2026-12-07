package main

import (
	"fmt"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// generatedSuffixes mark a secret the project makes up itself (a signing key,
// a salt), so `gen` can create it; anything else comes from someone else and
// is requested.
var generatedSuffixes = []string{"JWT_SECRET", "SESSION_SECRET", "SECRET_KEY_BASE", "ENCRYPTION_KEY", "APP_KEY", "_SALT"}

// secretsScan lists the env vars the project reads that neither the manifest
// nor the keychain provides, each with the command that would provide it. It
// reads names only: the keychain through List, never a value.
func secretsScan(args []string, c cmdIO, d secretsDeps) error {
	if len(args) != 0 {
		return newUsage(secretsUsage)
	}
	root := secrets.ProjectRoot(d.dir)
	needs, err := secrets.Scan(root)
	if err != nil {
		return err
	}
	manifest, err := secrets.LoadManifest(root)
	if err != nil {
		return err
	}
	stored, err := d.store.List()
	if err != nil {
		return err
	}
	missing, provided := secrets.Missing(needs, manifest, stored)
	tr := i18n.New(usageLang(c.env, ""))
	for _, n := range missing {
		args := i18n.Args{"name": n.Name, "at": fmt.Sprintf("%s:%d", n.Path, n.Line)}
		line := tr.T("cli.secrets.scan.request", args)
		if n.Name == "SECRET_KEY" || hasAnySuffix(n.Name, generatedSuffixes) {
			line = tr.T("cli.secrets.scan.gen", args)
		}
		fmt.Fprintln(c.stdout, line)
	}
	fmt.Fprintln(c.stdout, tr.N("cli.secrets.scan.provided", provided, nil))
	return nil
}

func hasAnySuffix(s string, suffixes []string) bool {
	for _, x := range suffixes {
		if strings.HasSuffix(s, x) {
			return true
		}
	}
	return false
}
