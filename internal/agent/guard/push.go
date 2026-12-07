package guard

import "strings"

// --- sending secrets to a remote service ----------------------------------

var (
	// uploaders carry a file to a remote host when a protected path is among
	// their arguments.
	uploaders = set("curl", "wget", "http", "https", "xh", "xhs", "scp", "rsync", "sftp", "nc", "ncat")
	// identityFlag takes the key that authenticates a scp, sftp or rsync
	// transfer, which is used, not sent.
	identityFlag = set("scp", "sftp", "rsync")
	// secretSetters are the commands that store a secret on a remote service,
	// each with the subcommand words that name the write.
	secretSetters = map[string][][]string{
		"gh":       {{"secret", "set"}, {"secret", "delete"}},
		"wrangler": {{"secret", "put"}, {"secret", "bulk"}},
		"fly":      {{"secrets", "set"}, {"secrets", "import"}},
		"flyctl":   {{"secrets", "set"}, {"secrets", "import"}},
		"heroku":   {{"config:set"}},
		"vercel":   {{"env", "add"}},
		"kubectl":  {{"create", "secret"}},
		"aws":      {{"secretsmanager", "put-secret-value"}, {"secretsmanager", "create-secret"}},
		"aval":     {{"secrets", "push"}},
	}
)

// pushesSecret reports a command that sends a secret to a remote service: an
// uploader given a protected file (curl -d @.env, scp ~/.ssh/id_rsa host:),
// or a CLI that stores a secret remotely (gh secret set, wrangler secret put).
func pushesSecret(name string, args []string, c Context) bool {
	if subs, ok := secretSetters[name]; ok {
		return hasSubcommand(args, subs)
	}
	if !uploaders[name] {
		return false
	}
	for i := 0; i < len(args); i++ {
		if args[i] == "-i" && identityFlag[name] {
			i++ // the value of -i is an identity, not a payload
			continue
		}
		for _, cand := range pathCandidates(args[i]) {
			if secretPath(cand, c) {
				return true
			}
		}
	}
	return false
}

// pathCandidates lists the paths an argument may hold: itself, and what
// follows an `=` or an `@` (-d @file, name=@file, --post-file=file). A URL is
// a host, not a file, so it yields none.
func pathCandidates(a string) []string {
	if strings.Contains(a, "://") {
		return nil
	}
	out := []string{a}
	if _, v, ok := strings.Cut(a, "="); ok {
		out = append(out, v)
		a = v
	}
	if _, v, ok := strings.Cut(a, "@"); ok {
		out = append(out, v)
	}
	return out
}

// hasSubcommand reports whether the operands (the words that are not flags)
// hold one of subs as consecutive words, so `gh -R o/r secret set` matches.
func hasSubcommand(args []string, subs [][]string) bool {
	var ops []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			ops = append(ops, a)
		}
	}
	for _, sub := range subs {
		for i := 0; i+len(sub) <= len(ops); i++ {
			if strings.Join(ops[i:i+len(sub)], " ") == strings.Join(sub, " ") {
				return true
			}
		}
	}
	return false
}
