package shot

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// audit is the render audit, evaluated in the page: it returns the clipped
// text and the overlapping controls. It is the only copy of that logic.
//
//go:embed audit.js
var audit string

const viewportHeight = 900

// Options is one capture.
type Options struct {
	Browser string // executable
	URL     string // what to load
	Widths  []int
	OutDir  string
	Slug    string // file name stem
}

// Shot is one width of a run.
type Shot struct {
	Width       int      `json:"width"`
	Path        string   `json:"path"`
	ScrollWidth int      `json:"scroll_width"`
	Height      int      `json:"height"`
	Clipped     []string `json:"clipped"`
	Overlaps    []string `json:"overlaps"`
}

// Report is the outcome of a run.
type Report struct {
	URL   string `json:"url"`
	Shots []Shot `json:"shots"`
}

// Run renders URL at each width, writes the PNGs and audits the layout. The
// browser is gone when it returns, whatever the outcome.
func Run(ctx context.Context, o Options) (*Report, error) {
	if err := os.MkdirAll(o.OutDir, 0o755); err != nil {
		return nil, err
	}
	b, err := Launch(ctx, o.Browser)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	pg, err := openPage(ctx, b)
	if err != nil {
		return nil, err
	}
	defer pg.ws.close()
	rep := &Report{URL: o.URL}
	for _, w := range o.Widths {
		s, err := capture(ctx, pg, o, w)
		if err != nil {
			return nil, err
		}
		rep.Shots = append(rep.Shots, s)
	}
	return rep, nil
}

// openPage creates a blank tab and connects to it.
func openPage(ctx context.Context, b *Browser) (*client, error) {
	ws, err := dial(ctx, b.WSURL)
	if err != nil {
		return nil, err
	}
	res, err := newClient(ws).call(ctx, "Target.createTarget", map[string]any{"url": "about:blank"})
	ws.close()
	if err != nil {
		return nil, err
	}
	var t struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(res, &t); err != nil || t.TargetID == "" {
		return nil, errors.New("the browser did not open a tab")
	}
	pws, err := dial(ctx, "ws://"+b.Addr+"/devtools/page/"+t.TargetID)
	if err != nil {
		return nil, err
	}
	return newClient(pws), nil
}

func capture(ctx context.Context, c *client, o Options, w int) (Shot, error) {
	s := Shot{Width: w, Path: filepath.Join(o.OutDir, fmt.Sprintf("%s-%d.png", o.Slug, w))}
	if _, err := c.call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": w, "height": viewportHeight, "deviceScaleFactor": 1, "mobile": false}); err != nil {
		return s, err
	}
	nav, err := c.call(ctx, "Page.navigate", map[string]any{"url": o.URL})
	if err != nil {
		return s, err
	}
	var n struct {
		ErrorText string `json:"errorText"`
	}
	if json.Unmarshal(nav, &n) == nil && n.ErrorText != "" {
		return s, fmt.Errorf("cannot load %s (%s)", o.URL, n.ErrorText)
	}
	if err := waitLoaded(ctx, c); err != nil {
		return s, err
	}
	var m struct {
		ScrollWidth int `json:"scrollWidth"`
		Height      int `json:"height"`
	}
	if err := eval(ctx, c, `({scrollWidth: document.documentElement.scrollWidth, height: document.documentElement.scrollHeight})`, &m); err != nil {
		return s, err
	}
	var a struct {
		Clipped  []string `json:"clipped"`
		Overlaps []string `json:"overlaps"`
	}
	if err := eval(ctx, c, "("+audit+")()", &a); err != nil {
		return s, err
	}
	s.ScrollWidth, s.Height, s.Clipped, s.Overlaps = m.ScrollWidth, m.Height, a.Clipped, a.Overlaps
	shot, err := c.call(ctx, "Page.captureScreenshot", map[string]any{
		"format": "png", "captureBeyondViewport": true, "fromSurface": true,
		"clip": map[string]any{"x": 0, "y": 0, "width": w, "height": max(m.Height, 1), "scale": 1}})
	if err != nil {
		return s, err
	}
	var d struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(shot, &d); err != nil {
		return s, err
	}
	png, err := base64.StdEncoding.DecodeString(d.Data)
	if err != nil || len(png) == 0 {
		return s, errors.New("the browser returned no image")
	}
	return s, os.WriteFile(s.Path, png, 0o644)
}

// waitLoaded polls until the document is complete, then lets late layout settle.
func waitLoaded(ctx context.Context, c *client) error {
	for {
		var state string
		if err := eval(ctx, c, "document.readyState", &state); err != nil {
			return err
		}
		if state == "complete" {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(30 * time.Millisecond):
		}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(150 * time.Millisecond):
		return nil
	}
}

// eval runs an expression in the page and decodes its value.
func eval(ctx context.Context, c *client, expr string, into any) error {
	res, err := c.call(ctx, "Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true})
	if err != nil {
		return err
	}
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(res, &r); err != nil {
		return err
	}
	if r.Exception != nil {
		return fmt.Errorf("the page script failed: %s", r.Exception.Text)
	}
	return json.Unmarshal(r.Result.Value, into)
}

// Problems lists what the layout got wrong, one line per finding. A single
// sideways pixel is rounding, not overflow.
func (r *Report) Problems() []string {
	var out []string
	for _, s := range r.Shots {
		if over := s.ScrollWidth - s.Width; over > 1 {
			out = append(out, fmt.Sprintf("@%dpx  horizontal overflow: scrollWidth %d > viewport %d (+%dpx)", s.Width, s.ScrollWidth, s.Width, over))
		}
		for _, c := range s.Clipped[:min(len(s.Clipped), 5)] {
			out = append(out, fmt.Sprintf("@%dpx  [clipped] %s", s.Width, c))
		}
		for _, c := range s.Overlaps[:min(len(s.Overlaps), 5)] {
			out = append(out, fmt.Sprintf("@%dpx  [overlap] %s", s.Width, c))
		}
	}
	return out
}
