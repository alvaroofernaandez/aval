package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/backup"
)

// tarGz builds a release archive holding one file.
func tarGz(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sumLine(archive []byte, name string) string {
	h := sha256.Sum256(archive)
	return hex.EncodeToString(h[:]) + "  " + name + "\n"
}

// fakeAttest records what it was asked to verify and what the file held.
type fakeAttest struct {
	absent   bool
	err      error
	verified [][]byte
}

func (f *fakeAttest) Available() bool { return !f.absent }

func (f *fakeAttest) Verify(_ context.Context, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	f.verified = append(f.verified, b)
	return f.err
}

// install is a throwaway installation: a binary on disk and an engine that
// would update it to v0.10.0.
type install struct {
	exe     string
	dir     string
	archive []byte
	engine  *Engine
	rel     *fakeReleases
	att     *fakeAttest
}

const oldBinary = "old-aval-binary"

func newInstall(t *testing.T) *install {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "aval")
	if err := os.WriteFile(exe, []byte(oldBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	archive := tarGz(t, "aval", []byte("new-aval-binary"))
	name := "aval_0.10.0_linux_amd64.tar.gz"
	rel := &fakeReleases{
		tags: []string{"v0.9.0", "v0.10.0"},
		assets: map[string][]byte{
			"v0.10.0/" + name:    archive,
			"v0.10.0/SHA256SUMS": []byte(sumLine(archive, name)),
		},
	}
	att := &fakeAttest{}
	return &install{exe: exe, dir: dir, archive: archive, rel: rel, att: att, engine: &Engine{
		Releases: rel, Attest: att, FS: osFS{}, Exe: exe,
		Store: backup.NewStore(home), StatePath: filepath.Join(home, ".aval-backup", "update.json"),
		Doctor:  func(context.Context, string) error { return nil },
		Current: Current{Version: "0.9.0"}, GOOS: "linux", GOARCH: "amd64",
	}}
}

// tree lists every file under dir with its content, to prove nothing changed.
func snapshot(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		out = append(out, p+"="+string(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func sameSnapshot(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestApplyReplacesTheBinaryWhenBothChecksPass(t *testing.T) {
	in := newInstall(t)
	res, err := in.engine.Apply(context.Background(), Options{Channel: Stable})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Applied || res.Target.Version != "0.10.0" {
		t.Fatalf("result = %+v, want applied 0.10.0", res)
	}
	got, _ := os.ReadFile(in.exe)
	if string(got) != "new-aval-binary" {
		t.Fatalf("binary = %q, want the new one", got)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(in.exe); fi.Mode().Perm()&0o100 == 0 {
			t.Fatalf("the replaced binary lost its execute bit: %v", fi.Mode())
		}
	}
}

// AC-2: a tampered artifact is rejected and not one file changes.
func TestApplyRejectsAChecksumMismatchAndChangesNothing(t *testing.T) {
	in := newInstall(t)
	in.rel.assets["v0.10.0/aval_0.10.0_linux_amd64.tar.gz"] = tarGz(t, "aval", []byte("evil-binary"))
	before := snapshot(t, in.dir)

	res, err := in.engine.Apply(context.Background(), Options{Channel: Stable})
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("err = %v, want ErrChecksumMismatch", err)
	}
	if res.Applied {
		t.Fatalf("a rejected update reported applied: %+v", res)
	}
	if after := snapshot(t, in.dir); !sameSnapshot(before, after) {
		t.Fatalf("the tree changed:\nbefore %v\nafter  %v", before, after)
	}
	if len(in.att.verified) != 0 {
		t.Fatal("a tampered archive reached the attestation step")
	}
}

func TestApplyRejectsAnArchiveSHA256SUMSDoesNotList(t *testing.T) {
	in := newInstall(t)
	in.rel.assets["v0.10.0/SHA256SUMS"] = []byte(sumLine(in.archive, "aval_0.10.0_darwin_arm64.tar.gz"))
	before := snapshot(t, in.dir)
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); !errors.Is(err, ErrChecksumMissing) {
		t.Fatalf("err = %v, want ErrChecksumMissing", err)
	}
	if after := snapshot(t, in.dir); !sameSnapshot(before, after) {
		t.Fatal("the tree changed")
	}
}

// AC-3: an attestation that does not verify aborts before anything is replaced.
func TestApplyAbortsOnAnInvalidAttestation(t *testing.T) {
	in := newInstall(t)
	in.att.err = errors.New("no matching attestation")
	before := snapshot(t, in.dir)
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); !errors.Is(err, ErrAttestation) {
		t.Fatalf("err = %v, want ErrAttestation", err)
	}
	if after := snapshot(t, in.dir); !sameSnapshot(before, after) {
		t.Fatal("the tree changed")
	}
	if len(in.att.verified) != 1 || !bytes.Equal(in.att.verified[0], in.archive) {
		t.Fatal("the attestation must be checked on the downloaded archive itself")
	}
}

// Fail closed: no gh, no update, unless the escape is explicit.
func TestApplyFailsClosedWithoutGH(t *testing.T) {
	in := newInstall(t)
	in.att.absent = true
	before := snapshot(t, in.dir)
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); !errors.Is(err, ErrAttestationUnavailable) {
		t.Fatalf("err = %v, want ErrAttestationUnavailable", err)
	}
	if after := snapshot(t, in.dir); !sameSnapshot(before, after) {
		t.Fatal("the tree changed")
	}

	res, err := in.engine.Apply(context.Background(), Options{Channel: Stable, SkipAttestation: true})
	if err != nil || !res.Applied {
		t.Fatalf("--skip-attestation: %+v, %v; want applied", res, err)
	}
	if len(in.att.verified) != 0 {
		t.Fatal("--skip-attestation still ran the verifier")
	}
}

// The checksum stays on even when the attestation is skipped.
func TestSkipAttestationKeepsTheChecksum(t *testing.T) {
	in := newInstall(t)
	in.att.absent = true
	in.rel.assets["v0.10.0/aval_0.10.0_linux_amd64.tar.gz"] = tarGz(t, "aval", []byte("evil-binary"))
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable, SkipAttestation: true}); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("err = %v, want ErrChecksumMismatch", err)
	}
}

func TestApplyWithNothingNewChangesNothing(t *testing.T) {
	in := newInstall(t)
	in.engine.Current.Version = "0.10.0"
	before := snapshot(t, in.dir)
	res, err := in.engine.Apply(context.Background(), Options{Channel: Stable})
	if err != nil || res.Applied {
		t.Fatalf("up to date: %+v, %v; want not applied", res, err)
	}
	if after := snapshot(t, in.dir); !sameSnapshot(before, after) {
		t.Fatal("the tree changed")
	}
}

func TestApplyRefusesMainAndDevBuilds(t *testing.T) {
	in := newInstall(t)
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Main}); !errors.Is(err, ErrNoBinaryForMain) {
		t.Fatalf("main: err = %v, want ErrNoBinaryForMain", err)
	}
	in.engine.Current.Version = "dev"
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); !errors.Is(err, ErrDevBuild) {
		t.Fatalf("dev: err = %v, want ErrDevBuild", err)
	}
}

func TestApplyRejectsAnArchiveWithoutTheBinary(t *testing.T) {
	in := newInstall(t)
	name := "aval_0.10.0_linux_amd64.tar.gz"
	empty := tarGz(t, "README.md", []byte("hi"))
	in.rel.assets["v0.10.0/"+name] = empty
	in.rel.assets["v0.10.0/SHA256SUMS"] = []byte(sumLine(empty, name))
	before := snapshot(t, in.dir)
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); !errors.Is(err, ErrArchive) {
		t.Fatalf("err = %v, want ErrArchive", err)
	}
	if after := snapshot(t, in.dir); !sameSnapshot(before, after) {
		t.Fatal("the tree changed")
	}
}
