package main

import (
	"errors"
	"fmt"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// dokployKeyName is the keychain secret that holds the Dokploy API key
// (ADR 0014): never a flag or an environment variable.
const dokployKeyName = "DOKPLOY_API_KEY"

// errNothingToPush: the project manifest names no secret.
var errNothingToPush = errors.New("the secrets manifest names no secret: nothing to push")

// secretsPush runs `aval secrets push dokploy --url URL --app ID [--env
// dev|prod]`: it sets the manifest's variables of that environment (dev by
// default, as exec), with their keychain values, on a Dokploy app, keeping
// the app's other variables. It prints the variable names, never a value.
func secretsPush(args []string, c cmdIO, d secretsDeps) error {
	runEnv, args, ok := execEnv(args)
	if !ok {
		return newUsage(secretsUsage)
	}
	flags := map[string]string{}
	for i := 1; i+1 < len(args); i += 2 {
		if args[i] != "--url" && args[i] != "--app" {
			return newUsage(secretsUsage)
		}
		flags[args[i]] = args[i+1]
	}
	if len(args) != 5 || args[0] != "dokploy" || flags["--url"] == "" || flags["--app"] == "" {
		return newUsage(secretsUsage)
	}
	all, err := secrets.LoadManifest(secrets.ProjectRoot(d.dir))
	if err != nil {
		return err
	}
	es, store := secrets.ForEnv(all, runEnv), secrets.RefuseEnv(secrets.RefusePending(d.store, all), all, runEnv)
	tr := d.tr(c)
	if len(es) == 0 {
		return localizedError{err: errNothingToPush, text: tr.T("cli.secrets.push.empty", nil)}
	}
	key, err := d.store.Get(dokployKeyName)
	if errors.Is(err, secrets.ErrNotFound) {
		return localizedError{err: err, text: tr.T("cli.secrets.push.no_key", i18n.Args{"name": dokployKeyName})}
	}
	if err != nil {
		return err
	}
	app := flags["--app"]
	vars, err := secrets.PushDokploy(store, es, secrets.Dokploy{URL: flags["--url"], App: app, Key: key})
	if err != nil {
		return pushError(c, d, app, err)
	}
	for _, v := range vars {
		fmt.Fprintln(c.stdout, v)
	}
	fmt.Fprintln(c.stderr, tr.N("cli.secrets.push.done", len(vars), i18n.Args{"app": app}))
	return nil
}

// pushError puts a push failure in the person's language. Every text names
// a variable, a step or a status, never a value.
func pushError(c cmdIO, d secretsDeps, app string, err error) error {
	tr := d.tr(c)
	var (
		lb *secrets.LineBreakError
		he *secrets.HTTPError
	)
	text := ""
	switch {
	case errors.As(err, &lb):
		text = tr.T("cli.secrets.push.line_break", i18n.Args{"var": lb.Var})
	case errors.As(err, &he):
		text = tr.T("cli.secrets.push.http", i18n.Args{"status": he.Status, "step": he.Step})
	case errors.Is(err, secrets.ErrInsecureURL):
		text = tr.T("cli.secrets.push.insecure", nil)
	case errors.Is(err, secrets.ErrUnexpectedResponse):
		text = tr.T("cli.secrets.push.unexpected", i18n.Args{"app": app})
	default:
		return localizeExec(err, c, d)
	}
	return localizedError{err: err, text: text}
}
