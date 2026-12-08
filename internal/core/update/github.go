package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// Repo is the repository releases come from.
const Repo = "alvaroofernaandez/aval"

// ErrStatus is a release server that answered with an error status.
var ErrStatus = errors.New("update: unexpected response from the release server")

// maxAsset caps one download.
const maxAsset = 300 << 20

// GitHub is the real Releases: the GitHub API for tags and the head of a
// branch, the release download host for assets.
type GitHub struct {
	Repo      string
	API       string // https://api.github.com
	Downloads string // https://github.com
	HTTP      *http.Client
}

// NewGitHub returns the client for Repo.
func NewGitHub() *GitHub {
	return &GitHub{
		Repo: Repo, API: "https://api.github.com", Downloads: "https://github.com",
		HTTP: &http.Client{Timeout: 5 * time.Minute},
	}
}

func (g *GitHub) get(ctx context.Context, url, accept string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := g.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s: %s", ErrStatus, url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// Tags lists every v* tag, up to 500.
func (g *GitHub) Tags(ctx context.Context) ([]string, error) {
	var tags []string
	for page := 1; page <= 5; page++ {
		url := fmt.Sprintf("%s/repos/%s/git/matching-refs/tags/v?per_page=100&page=%d", g.API, g.Repo, page)
		body, err := g.get(ctx, url, "application/vnd.github+json", 8<<20)
		if err != nil {
			return nil, err
		}
		var refs []struct {
			Ref string `json:"ref"`
		}
		if err := json.Unmarshal(body, &refs); err != nil {
			return nil, fmt.Errorf("update: tags: %w", err)
		}
		for _, r := range refs {
			tags = append(tags, strings.TrimPrefix(r.Ref, "refs/tags/"))
		}
		if len(refs) < 100 {
			break
		}
	}
	return tags, nil
}

// Head is the commit SHA at the tip of a branch.
func (g *GitHub) Head(ctx context.Context, branch string) (string, error) {
	url := fmt.Sprintf("%s/repos/%s/commits/%s", g.API, g.Repo, branch)
	body, err := g.get(ctx, url, "application/vnd.github.sha", 1<<10)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(body)), nil
}

// Download fetches one asset of a release.
func (g *GitHub) Download(ctx context.Context, tag, name string) ([]byte, error) {
	url := fmt.Sprintf("%s/%s/releases/download/%s/%s", g.Downloads, g.Repo, tag, name)
	return g.get(ctx, url, "", maxAsset)
}

// GHAttestor verifies build provenance with `gh attestation verify`, pinned to
// the repository and to the release workflow that signs the archives.
type GHAttestor struct {
	Repo     string
	LookPath func(string) (string, error)
	Run      func(ctx context.Context, name string, args ...string) error
}

// NewGHAttestor returns the real verifier.
func NewGHAttestor() *GHAttestor {
	return &GHAttestor{
		Repo: Repo, LookPath: exec.LookPath,
		Run: func(ctx context.Context, name string, args ...string) error {
			out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
			if err != nil {
				return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
			}
			return nil
		},
	}
}

// Available reports whether gh is on PATH.
func (a *GHAttestor) Available() bool {
	_, err := a.LookPath("gh")
	return err == nil
}

// Verify runs gh attestation verify on the file.
func (a *GHAttestor) Verify(ctx context.Context, path string) error {
	return a.Run(ctx, "gh", "attestation", "verify", path,
		"--repo", a.Repo,
		"--signer-workflow", a.Repo+"/.github/workflows/release.yml")
}
