package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/core/bugreport"
	"github.com/alvaroofernaandez/aval/internal/core/deps"
	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/core/manifest"
	"github.com/alvaroofernaandez/aval/internal/core/plan"
	"github.com/alvaroofernaandez/aval/internal/core/platform"
	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

// bugreportLogLines is how many records of each log the archive keeps.
const bugreportLogLines = 200

// runBugreport is `aval bugreport [--out FILE] [--preview] [--no-logs]`: a
// local, redacted tar.gz for debugging from another machine. Every member is
// collected by name from a fixed list (never a directory walk), redacted, and
// scanned again; a secret that survives aborts before any file exists.
func runBugreport(args []string, repoFlag string, flags uiFlags, c cmdIO) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	usage := tr.T("cli.bugreport.usage", nil)
	fs := newFlagSet("bugreport", io.Discard)
	out := fs.String("out", "", "archive path (default aval-bugreport-<date>.tar.gz in the current directory)")
	preview := fs.Bool("preview", false, "list what would go in and the redaction count; write nothing")
	noLogs := fs.Bool("no-logs", false, "leave the logs section out")
	if err := fs.Parse(args); err != nil {
		return &usageError{msg: usage + ": " + err.Error(), err: err}
	}
	if fs.NArg() > 0 {
		return newUsage(fmt.Sprintf("%s: unexpected argument %q", usage, strings.Join(fs.Args(), " ")))
	}
	home, err := userHomeDir(c.env)
	if err != nil {
		return err
	}

	now := time.Now()
	rep, err := bugreport.Build(collectBugreport(repoFlag, home, *noLogs, now, c), bugreport.Options{
		Home: home, User: bugreportUser(c.env, home), Redact: relay.Redact,
	})
	if err != nil {
		return err
	}
	if *preview {
		for _, m := range rep.Members {
			fmt.Fprintln(c.stdout, tr.T("cli.bugreport.preview.row", i18n.Args{"name": m.Name, "bytes": fmt.Sprint(len(m.Data))}))
		}
		fmt.Fprintln(c.stdout, tr.N("cli.bugreport.preview.total", rep.Redactions, nil))
		return nil
	}
	var buf bytes.Buffer
	if err := rep.WriteTar(&buf, now); err != nil {
		return err
	}
	path := *out
	if path == "" {
		path = "aval-bugreport-" + now.Format("2006-01-02") + ".tar.gz"
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		return err
	}
	fmt.Fprintln(c.stdout, tr.T("cli.bugreport.written", i18n.Args{"path": tildePath(path, home)}))
	return nil
}

// bugreportUser is the account name to anonymise: the environment's, else the
// home folder's name.
func bugreportUser(getenv func(string) string, home string) string {
	for _, k := range []string{"USER", "LOGNAME", "USERNAME"} {
		if v := getenv(k); v != "" {
			return v
		}
	}
	return filepath.Base(home)
}

// collectBugreport gathers the members. A section that cannot be collected is
// named in unavailable.txt instead of failing: the report exists to debug a
// machine that is already broken.
func collectBugreport(repoFlag, home string, noLogs bool, now time.Time, c cmdIO) []bugreport.Member {
	var ms []bugreport.Member
	var missing []string
	add := func(name string, data []byte) { ms = append(ms, bugreport.Member{Name: name, Data: data}) }

	b := currentBuild()
	add("version.txt", []byte(fmt.Sprintf("aval %s (%s, %s)\n%s/%s %s\n%s\n",
		b.Version, b.Commit, b.Date, runtime.GOOS, runtime.GOARCH, runtime.Version(), platform.Detect().Display())))

	if repo, err := resolveRepoWith(repoFlag, c.env); err != nil {
		missing = append(missing, "doctor.json, managed-files.txt: no aval checkout found")
	} else {
		var buf bytes.Buffer
		if err := doctor.RenderJSON(&buf, doctor.Run(doctorOptions(repo, home))); err != nil {
			missing = append(missing, "doctor.json: "+err.Error())
		} else {
			add("doctor.json", buf.Bytes())
		}
		if text, err := managedFiles(repo, home); err != nil {
			missing = append(missing, "managed-files.txt: "+err.Error())
		} else {
			add("managed-files.txt", []byte(text))
		}
	}

	if j, err := depsInventoryJSON(c); err != nil {
		missing = append(missing, "deps.json: "+err.Error())
	} else {
		add("deps.json", j)
	}

	if !noLogs {
		if deny := readOrEmpty(guard.LastDenyPath(c.env, home)); deny != "" {
			add("logs/guard-last-deny.txt", []byte(deny))
		}
		if j := relayMetricsTail(c.env); len(j) > 0 {
			add("logs/relay-metrics.jsonl", j)
		}
	}
	if len(missing) > 0 {
		add("unavailable.txt", []byte(strings.Join(missing, "\n")+"\n"))
	}
	return ms
}

// depsInventoryJSON is `aval deps --json` for every layer.
func depsInventoryJSON(c cmdIO) ([]byte, error) {
	m, err := deps.Embedded()
	if err != nil {
		return nil, err
	}
	prober := c.prober
	if prober == nil {
		prober = deps.SystemProber{GOOS: runtime.GOOS, Getenv: c.env}
	}
	var buf bytes.Buffer
	err = renderDepsJSON(&buf, deps.Check(context.Background(), m.Entries, prober, deps.DefaultTimeout))
	return buf.Bytes(), err
}

// managedFiles lists each file the manifest installs by its home-relative
// label and the sha256 of its source in the repository: the hash, never the
// content.
func managedFiles(repo, home string) (string, error) {
	m, err := manifest.Load(filepath.Join(repo, "install.manifest"))
	if err != nil {
		return "", err
	}
	p, err := plan.Build(m, plan.Options{Repo: repo, Home: home, GOOS: runtime.GOOS})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, g := range p.Groups {
		for _, a := range g.Actions {
			fmt.Fprintf(&b, "%s  %s\n", fileDigest(a.Source), a.Label)
		}
	}
	return b.String(), nil
}

func fileDigest(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "unreadable"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// bugMetric is the allow-listed part of a relay metric: no session id, no
// repository path.
type bugMetric struct {
	At      time.Time `json:"at"`
	Trigger string    `json:"trigger"`
	Action  string    `json:"action"`
	Source  string    `json:"source"`
	Before  int       `json:"tokens_before"`
	After   int       `json:"tokens_after"`
	Floor   int       `json:"floor"`
}

// relayMetricsTail is the last bugreportLogLines relay records, one JSON
// object per line.
func relayMetricsTail(getenv func(string) string) []byte {
	store, ok := relayStore(getenv)
	if !ok {
		return nil
	}
	ms, err := store.ReadMetrics()
	if err != nil {
		return nil
	}
	ms = ms[max(0, len(ms)-bugreportLogLines):]
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	enc := json.NewEncoder(w)
	for _, m := range ms {
		_ = enc.Encode(bugMetric{m.At, m.Trigger, m.Action, m.Source, m.Before, m.After, m.Floor})
	}
	_ = w.Flush()
	return buf.Bytes()
}

var _ = statefs.Metric{}
