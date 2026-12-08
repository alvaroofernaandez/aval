package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/backup"
	"github.com/alvaroofernaandez/aval/internal/core/update"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// chanReleases serves one stable release and counts every call.
type chanReleases struct {
	tags   []string
	head   string
	assets map[string][]byte
	err    error
	calls  int
}

func (f *chanReleases) Tags(context.Context) ([]string, error) { f.calls++; return f.tags, f.err }
func (f *chanReleases) Head(context.Context, string) (string, error) {
	f.calls++
	return f.head, f.err
}
func (f *chanReleases) Download(_ context.Context, tag, name string) ([]byte, error) {
	f.calls++
	if b, ok := f.assets[tag+"/"+name]; ok {
		return b, f.err
	}
	return nil, errors.New("404")
}

type chanAttest struct{ called int }

func (a *chanAttest) Available() bool { return true }
func (a *chanAttest) Verify(context.Context, string) error {
	a.called++
	return nil
}

type chanInstall struct {
	exe  string
	rel  *chanReleases
	att  *chanAttest
	deps updateDeps
}

func newChanInstall(t *testing.T, current string) *chanInstall {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "aval")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "aval", Mode: 0o755, Size: 3})
	_, _ = tw.Write([]byte("new"))
	_ = tw.Close()
	_ = gz.Close()
	name := "aval_0.10.0_linux_amd64.tar.gz"
	sum := sha256.Sum256(buf.Bytes())
	rel := &chanReleases{tags: []string{"v0.9.0", "v0.10.0"}, head: "abcdef1234", assets: map[string][]byte{
		"v0.10.0/" + name:    buf.Bytes(),
		"v0.10.0/SHA256SUMS": []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n"),
	}}
	att := &chanAttest{}
	home := t.TempDir()
	return &chanInstall{exe: exe, rel: rel, att: att, deps: updateDeps{
		Releases: rel, Attest: att, FS: update.NewFS(), Exe: exe,
		Store: backup.NewStore(home), StatePath: filepath.Join(home, ".aval-backup", "update.json"),
		Doctor:  func(context.Context, string) error { return nil },
		Current: update.Current{Version: current, Commit: "1111111"}, GOOS: "linux", GOARCH: "amd64",
	}}
}

func runChan(in *chanInstall, lang i18n.Lang, args ...string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	err = runUpdateChannels(args, in.deps, &out, &errOut, i18n.New(lang))
	return out.String(), errOut.String(), err
}

func exeBytes(t *testing.T, in *chanInstall) string {
	t.Helper()
	b, err := os.ReadFile(in.exe)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdateArgsRouting(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		wantLegacy bool
	}{
		{nil, true},
		{[]string{"--channel", "main"}, true},
		{[]string{"--channel", "main", "--check"}, false},
		{[]string{"--channel", "stable"}, false},
		{[]string{"--check"}, false},
		{[]string{"--rollback"}, false},
		{[]string{"--skip-attestation"}, false},
		// The documented `aval update --dry-run` keeps its checkout preview.
		{[]string{"--dry-run"}, true},
		{[]string{"--channel", "main", "--dry-run"}, true},
		// On a binary install a dry run is a check: nothing is downloaded.
		{[]string{"--channel", "stable", "--dry-run"}, false},
	} {
		got, err := parseUpdateArgs(tc.args, io.Discard)
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if got.legacy() != tc.wantLegacy {
			t.Errorf("%v: legacy = %v, want %v", tc.args, got.legacy(), tc.wantLegacy)
		}
	}
	if _, err := parseUpdateArgs([]string{"--channel", "nightly"}, io.Discard); !errors.Is(err, update.ErrUnknownChannel) {
		t.Fatalf("err = %v, want ErrUnknownChannel", err)
	}
	for _, args := range [][]string{{"--rollback", "--check"}, {"--rollback", "--channel", "stable"}} {
		if _, err := parseUpdateArgs(args, io.Discard); !errors.Is(err, errUpdateUsage) {
			t.Errorf("%v: err = %v, want errUpdateUsage", args, err)
		}
	}
}

// AC-6: --check changes nothing and succeeds with or without a newer version.
func TestUpdateCheckChangesNothingAndSucceeds(t *testing.T) {
	for name, current := range map[string]string{"newer exists": "0.9.0", "up to date": "0.10.0"} {
		t.Run(name, func(t *testing.T) {
			in := newChanInstall(t, current)
			for _, args := range [][]string{{"--check"}, {"--check", "--channel", "main"}} {
				out, _, err := runChan(in, i18n.English, args...)
				if err != nil {
					t.Fatalf("%v: %v", args, err)
				}
				if out == "" {
					t.Fatalf("%v printed nothing", args)
				}
			}
			if got := exeBytes(t, in); got != "old" {
				t.Fatalf("--check changed the binary to %q", got)
			}
			if in.att.called != 0 {
				t.Fatal("--check ran the verifier")
			}
			if _, err := os.Stat(in.deps.StatePath); !os.IsNotExist(err) {
				t.Fatalf("--check recorded state (stat err %v)", err)
			}
			if runs, _ := in.deps.Store.List(); len(runs) != 0 {
				t.Fatalf("--check made %d backup runs", len(runs))
			}
		})
	}
}

func TestUpdateCheckOfflineIsAnErrorNotASilentZero(t *testing.T) {
	in := newChanInstall(t, "0.9.0")
	in.rel.err = &netErr{}
	if _, _, err := runChan(in, i18n.English, "--check"); !errors.Is(err, update.ErrOffline) {
		t.Fatalf("err = %v, want ErrOffline", err)
	}
}

type netErr struct{}

func (*netErr) Error() string   { return "dial tcp: no route to host" }
func (*netErr) Timeout() bool   { return false }
func (*netErr) Temporary() bool { return false }

func TestUpdateStableAppliesThenRollsBack(t *testing.T) {
	in := newChanInstall(t, "0.9.0")
	if _, _, err := runChan(in, i18n.English, "--channel", "stable"); err != nil {
		t.Fatal(err)
	}
	if got := exeBytes(t, in); got != "new" {
		t.Fatalf("binary = %q, want the new one", got)
	}
	if _, _, err := runChan(in, i18n.English, "--rollback"); err != nil {
		t.Fatal(err)
	}
	if got := exeBytes(t, in); got != "old" {
		t.Fatalf("after --rollback the binary = %q, want the old one", got)
	}
}

func TestUpdateFailingDoctorIsReportedAndRestored(t *testing.T) {
	in := newChanInstall(t, "0.9.0")
	in.deps.Doctor = func(context.Context, string) error { return errors.New("doctor failed") }
	_, _, err := runChan(in, i18n.English, "--skip-attestation")
	if !errors.Is(err, update.ErrDoctorFailed) {
		t.Fatalf("err = %v, want ErrDoctorFailed", err)
	}
	if got := exeBytes(t, in); got != "old" {
		t.Fatalf("binary = %q, want the old one restored", got)
	}
}

// Every sentinel an update can return reads in the person's language and
// keeps its identity.
func TestUpdateErrorsAreLocalized(t *testing.T) {
	for _, sentinel := range []error{
		update.ErrOffline, update.ErrNoStableRelease, update.ErrChecksumMismatch, update.ErrChecksumMissing,
		update.ErrAttestation, update.ErrAttestationUnavailable, update.ErrArchive, update.ErrDevBuild,
		update.ErrNoBinaryForMain, update.ErrDoctorFailed, update.ErrNoPrevious, update.ErrRestoreFailed,
		update.ErrUnknownChannel, update.ErrStatus, errUpdateUsage,
	} {
		en := localizeErr(i18n.New(i18n.English), sentinel)
		es := localizeErr(i18n.New(i18n.Spanish), sentinel)
		if !errors.Is(en, sentinel) || !errors.Is(es, sentinel) {
			t.Errorf("%v lost its identity", sentinel)
		}
		// Catalog parity is internal/i18n's test; here each sentinel must map to a key.
		var le localizedError
		if !errors.As(en, &le) || !errors.As(es, &le) {
			t.Errorf("%v has no catalog text", sentinel)
		}
	}
}

func TestUpdateDryRunOnAChannelDownloadsNothing(t *testing.T) {
	in := newChanInstall(t, "0.9.0")
	if _, _, err := runChan(in, i18n.English, "--channel", "stable", "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if got := exeBytes(t, in); got != "old" {
		t.Fatalf("--dry-run changed the binary to %q", got)
	}
	if in.att.called != 0 {
		t.Fatal("--dry-run reached the verifier")
	}
}
