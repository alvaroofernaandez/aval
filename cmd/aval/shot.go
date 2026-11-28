package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/design/shot"
	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
)

// errShotFile is a target that is neither a URL nor an existing file.
var errShotFile = errors.New("file not found")

const (
	shotUsage   = "usage: aval shot <url | file.html> [--widths=390,768,1440] [--out=dir]"
	shotTimeout = 90 * time.Second
)

// shotDeps is the machine `aval shot` runs on; nil fields are the real one.
type shotDeps struct {
	detect func() (string, error)
	run    func(context.Context, shot.Options) (*shot.Report, error)
}

func (d *shotDeps) browser(c cmdIO) (string, error) {
	if d != nil && d.detect != nil {
		return d.detect()
	}
	return shot.Detect(runtime.GOOS, c.env, func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir()
	})
}

func (d *shotDeps) render(ctx context.Context, o shot.Options) (*shot.Report, error) {
	if d != nil && d.run != nil {
		return d.run(ctx, o)
	}
	return shot.Run(ctx, o)
}

// runShot is `aval shot`: full-page screenshots at each width plus the layout
// audit. A missing browser, an unloadable page and any finding exit 1; nothing
// but a clean audit is a pass.
func runShot(args []string, c cmdIO) error {
	fs := newFlagSet("shot", c.stderr)
	widths := fs.String("widths", "390,768,1440", "viewport widths in px, comma separated")
	out := fs.String("out", "", "where the PNGs go (default: .design/shots of the project)")
	target, flags := "", []string(nil)
	for _, a := range args {
		if !strings.HasPrefix(a, "-") && target == "" {
			target = a
			continue
		}
		flags = append(flags, a)
	}
	if err := fs.Parse(flags); err != nil || target == "" || fs.NArg() > 0 {
		return newUsage(shotUsage)
	}
	ws, err := parseWidths(*widths)
	if err != nil {
		return err
	}
	pageURL, slug, err := shotTarget(target)
	if err != nil {
		return err
	}
	dir := *out
	if dir == "" {
		wd, _ := os.Getwd()
		root := facts.Root(wd)
		if root == "" {
			root = wd
		}
		dir = filepath.Join(root, ".design", "shots")
	}
	exe, err := c.shot.browser(c)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), shotTimeout)
	defer cancel()
	rep, err := c.shot.render(ctx, shot.Options{Browser: exe, URL: pageURL, Widths: ws, OutDir: dir, Slug: slug})
	if err != nil {
		return fmt.Errorf("shot: %w (a page that cannot be rendered is not a pass)", err)
	}
	return printShot(c, rep, dir)
}

func printShot(c cmdIO, rep *shot.Report, dir string) error {
	ui, err := langOnlySettings(uiFlags{}, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	fmt.Fprintln(c.stdout, "shot:", rep.URL)
	for _, s := range rep.Shots {
		fmt.Fprintf(c.stdout, "  %dpx  %s  scrollWidth=%d height=%d clipped=%d overlaps=%d\n", s.Width, s.Path, s.ScrollWidth, s.Height, len(s.Clipped), len(s.Overlaps))
	}
	if problems := rep.Problems(); len(problems) > 0 {
		fmt.Fprintln(c.stdout, tr.T("cli.shot.fail", nil))
		for _, p := range problems {
			fmt.Fprintln(c.stdout, "  x "+p)
		}
		return errChecksFailed
	}
	fmt.Fprintln(c.stdout, tr.T("cli.shot.ok", i18n.Args{"count": len(rep.Shots), "dir": dir}))
	return nil
}

func parseWidths(s string) ([]int, error) {
	var out []int
	for _, p := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 200 || n > 10000 {
			return nil, newUsage(shotUsage + "\n(widths are whole pixels between 200 and 10000)")
		}
		out = append(out, n)
	}
	return out, nil
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// shotTarget turns the argument into the URL to load and the file name stem.
func shotTarget(target string) (pageURL, slug string, err error) {
	if u, perr := url.Parse(target); perr == nil && u.Scheme != "" && u.Host != "" {
		return target, stem(u.Host + u.Path), nil
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", "", err
	}
	if _, err := os.Stat(abs); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("%w: %s", errShotFile, abs)
		}
		return "", "", err
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	if runtime.GOOS == "windows" {
		u.Path = "/" + u.Path
	}
	base := filepath.Base(target)
	return u.String(), stem(strings.TrimSuffix(base, filepath.Ext(base))), nil
}

func stem(s string) string {
	s = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		return "page"
	}
	return s
}
