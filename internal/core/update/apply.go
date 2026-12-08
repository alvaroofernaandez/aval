package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/release"
)

var (
	// ErrChecksumMismatch is an archive whose SHA256 differs from SHA256SUMS.
	ErrChecksumMismatch = errors.New("update: checksum mismatch")
	// ErrChecksumMissing is a SHA256SUMS that does not list the archive.
	ErrChecksumMissing = errors.New("update: archive missing from SHA256SUMS")
	// ErrAttestation is an archive whose attestation did not verify.
	ErrAttestation = errors.New("update: attestation did not verify")
	// ErrAttestationUnavailable is a missing gh with no --skip-attestation: the
	// update fails closed.
	ErrAttestationUnavailable = errors.New("update: gh is not available to verify the attestation")
	// ErrArchive is an archive that holds no usable binary.
	ErrArchive = errors.New("update: unusable release archive")
	// ErrDevBuild is a build with no release version: nothing to compare with.
	ErrDevBuild = errors.New("update: a dev build is not updated from a release")
	// ErrNoBinaryForMain is --channel main on a binary install: a release
	// publishes no binary for the head of main.
	ErrNoBinaryForMain = errors.New("update: main publishes no binary; use a source checkout")
)

// Attestor checks the build provenance of a file: `gh attestation verify`.
type Attestor interface {
	// Available reports whether the verifier can run at all.
	Available() bool
	// Verify checks the file at path; any error means it did not verify.
	Verify(ctx context.Context, path string) error
}

// FS is the part of the file system an update touches.
type FS interface {
	// Stage writes data to a file the verifier can read; cleanup removes it.
	Stage(name string, data []byte) (path string, cleanup func(), err error)
	// Replace writes data over path atomically, keeping its mode.
	Replace(path string, data []byte, mode os.FileMode) error
}

// Options tune Apply.
type Options struct {
	Channel         Channel
	SkipAttestation bool
}

// Result is what Apply did.
type Result struct {
	Target  Target
	Applied bool
}

// maxBinary caps what an archive may expand to.
const maxBinary = 256 << 20

// Apply downloads the target of a channel, verifies it and replaces the
// running binary. Nothing is replaced before both checks pass.
func (e *Engine) Apply(ctx context.Context, opt Options) (Result, error) {
	if opt.Channel == Main {
		return Result{}, ErrNoBinaryForMain
	}
	if _, err := release.Parse(e.Current.Version); err != nil {
		return Result{}, ErrDevBuild
	}
	t, err := e.resolve(ctx, Stable)
	if err != nil {
		return Result{}, lookupErr(err)
	}
	res := Result{Target: t}
	if !t.Newer {
		return res, nil
	}
	bin, err := e.fetch(ctx, t, opt.SkipAttestation)
	if err != nil {
		return res, err
	}
	if err := e.FS.Replace(e.Exe, bin, 0o755); err != nil {
		return res, fmt.Errorf("update: replace %s: %w", e.Exe, err)
	}
	res.Applied = true
	return res, nil
}

// fetch downloads the archive of a target and returns its binary once the
// checksum and the attestation both hold. It writes nothing but a temp file.
func (e *Engine) fetch(ctx context.Context, t Target, skipAttest bool) ([]byte, error) {
	goos, goarch := e.GOOS, e.GOARCH
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	name := fmt.Sprintf("aval_%s_%s_%s%s", t.Version, goos, goarch, ext)

	sums, err := e.Releases.Download(ctx, t.Tag, "SHA256SUMS")
	if err != nil {
		return nil, lookupErr(err)
	}
	archive, err := e.Releases.Download(ctx, t.Tag, name)
	if err != nil {
		return nil, lookupErr(err)
	}
	if err := checkSum(sums, name, archive); err != nil {
		return nil, err
	}

	if !skipAttest {
		if e.Attest == nil || !e.Attest.Available() {
			return nil, ErrAttestationUnavailable
		}
		path, cleanup, err := e.FS.Stage(name, archive)
		if err != nil {
			return nil, err
		}
		defer cleanup()
		if err := e.Attest.Verify(ctx, path); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrAttestation, err)
		}
	}
	return extractBinary(archive, goos)
}

// checkSum looks the archive up in SHA256SUMS ("<hex>  <name>" per line).
func checkSum(sums []byte, name string, archive []byte) error {
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = strings.ToLower(f[0])
			break
		}
	}
	if want == "" {
		return fmt.Errorf("%w: %s", ErrChecksumMissing, name)
	}
	got := sha256.Sum256(archive)
	if hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("%w: %s", ErrChecksumMismatch, name)
	}
	return nil
}

// extractBinary reads the aval executable out of a release archive.
func extractBinary(archive []byte, goos string) ([]byte, error) {
	if goos == "windows" {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrArchive, err)
		}
		for _, f := range zr.File {
			if f.Name == "aval.exe" {
				rc, err := f.Open()
				if err != nil {
					return nil, fmt.Errorf("%w: %w", ErrArchive, err)
				}
				defer rc.Close()
				return readCapped(rc)
			}
		}
		return nil, fmt.Errorf("%w: no aval.exe", ErrArchive)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrArchive, err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: no aval", ErrArchive)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrArchive, err)
		}
		if h.Typeflag == tar.TypeReg && h.Name == "aval" {
			return readCapped(tr)
		}
	}
}

func readCapped(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBinary+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrArchive, err)
	}
	if len(b) > maxBinary || len(b) == 0 {
		return nil, fmt.Errorf("%w: unexpected size", ErrArchive)
	}
	return b, nil
}
