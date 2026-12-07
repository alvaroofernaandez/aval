package secrets

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrInsecureURL: the Dokploy URL is not https, nor http to a loopback host.
	ErrInsecureURL = errors.New("dokploy url must be https (plain http only to a loopback host)")
	// ErrUnexpectedResponse: application.one did not return the app asked for
	// with its env fields, so nothing is written.
	ErrUnexpectedResponse = errors.New("unexpected dokploy response: nothing written")
)

// HTTPError is a Dokploy request that did not answer 2xx. It carries the
// step and the status only, never the body, which could echo a value.
type HTTPError struct {
	Step   string
	Status int
}

func (e *HTTPError) Error() string { return fmt.Sprintf("dokploy %s: HTTP %d", e.Step, e.Status) }

// LineBreakError names the variable whose value holds a line break, which
// would break the one-line-per-variable env text.
type LineBreakError struct{ Var string }

func (e *LineBreakError) Error() string { return "the value of " + e.Var + " holds a line break" }

// Dokploy is the application PushDokploy writes to (ADR 0014): the server
// URL, the application id and the API key sent as x-api-key.
type Dokploy struct{ URL, App, Key string }

// dokployClient has a timeout and follows no redirect, which would carry the
// API key to another host.
var dokployClient = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// PushDokploy sets the env vars es names, with their values from s, on a
// Dokploy application and returns the vars it set. saveEnvironment replaces
// the whole env, so the app's env is read first and every other line kept
// (ADR 0014). A value is never returned or put in an error.
func PushDokploy(s Store, es []Entry, d Dokploy) ([]string, error) {
	base, err := dokployBase(d.URL)
	if err != nil {
		return nil, err
	}
	vars, values := make([]string, len(es)), map[string]string{}
	for i, e := range es {
		v, err := s.Get(e.Name)
		if err != nil {
			return nil, err
		}
		if strings.ContainsAny(v, "\r\n") {
			return nil, &LineBreakError{Var: e.Var}
		}
		vars[i], values[e.Var] = e.Var, v
	}
	var app map[string]json.RawMessage
	q := url.Values{"applicationId": {d.App}}
	if err := dokployDo(d, http.MethodGet, base+"/api/application.one?"+q.Encode(), "application.one", nil, &app); err != nil {
		return nil, err
	}
	var id string
	var env *string
	if json.Unmarshal(app["applicationId"], &id) != nil || id != d.App || json.Unmarshal(app["env"], &env) != nil ||
		app["buildArgs"] == nil || app["buildSecrets"] == nil || app["createEnvFile"] == nil {
		return nil, ErrUnexpectedResponse
	}
	body := map[string]any{"applicationId": d.App, "env": mergeEnv(env, vars, values),
		"buildArgs": app["buildArgs"], "buildSecrets": app["buildSecrets"], "createEnvFile": app["createEnvFile"]}
	if err := dokployDo(d, http.MethodPost, base+"/api/application.saveEnvironment", "application.saveEnvironment", body, nil); err != nil {
		return nil, err
	}
	return vars, nil
}

// dokployBase checks raw is https, or http to a loopback host, and returns
// it without a trailing slash.
func dokployBase(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", ErrInsecureURL
	}
	ip := net.ParseIP(u.Hostname())
	loopback := u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return "", ErrInsecureURL
	}
	return strings.TrimRight(raw, "/"), nil
}

// dokployDo sends one request with the API key and decodes a 2xx answer into
// out when out is not nil.
func dokployDo(d Dokploy, method, target, step string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set("x-api-key", d.Key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := dokployClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return &HTTPError{Step: step, Status: resp.StatusCode}
	}
	if out != nil && json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out) != nil {
		return ErrUnexpectedResponse
	}
	return nil
}

// mergeEnv replaces the line of each var in env, or appends it in order, and
// keeps every other line. A var set twice in env keeps its first line only.
func mergeEnv(env *string, vars []string, values map[string]string) string {
	var out []string
	done := map[string]bool{}
	if env != nil && strings.TrimSpace(*env) != "" {
		for _, line := range strings.Split(strings.TrimRight(*env, "\n"), "\n") {
			k, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
			k = strings.TrimSpace(k)
			if v, ok := values[k]; ok {
				if !done[k] {
					out = append(out, k+"="+v)
				}
				done[k] = true
				continue
			}
			out = append(out, line)
		}
	}
	for _, k := range vars {
		if !done[k] {
			out = append(out, k+"="+values[k])
		}
	}
	return strings.Join(out, "\n")
}
