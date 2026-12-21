// Package cove is a Go client for the REST API of a running Cove server
// (https://yourcove.net).
//
// It has no dependencies outside the standard library and does not impose an
// HTTP client: pass your own with [WithHTTPClient].
//
//	c := cove.NewClient("http://localhost:5073", cove.WithAPIToken(token))
//	v, err := c.FindVideoByPath(ctx, "/media/clip.mp4")
//
// Cove's API is unversioned. Each release of this package is tested against
// one Cove release, [TestedCoveVersion]; see [Client.Status].
package cove

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// TestedCoveVersion is the Cove release this package is tested against.
const TestedCoveVersion = "1.9.0"

// DefaultMaxResponseBytes caps how much of a response is read.
const DefaultMaxResponseBytes = 50 << 20

const maxErrorBody = 2048

// Sentinel errors, matched with errors.Is.
var (
	// ErrNotFound means Cove answered 404, or a lookup matched nothing.
	ErrNotFound = errors.New("cove: not found")
	// ErrConflict means Cove answered 409: usually a create whose name is
	// already taken, compared case-insensitively. Re-find, then use that.
	ErrConflict = errors.New("cove: conflict")
	// ErrNoFilePaths means Cove withheld file paths: the token lacks
	// permission to read files, so path matching cannot work.
	ErrNoFilePaths = errors.New("cove: token cannot read file paths")
)

// HTTPError is a non-2xx response. Cove answers in several shapes:
// {"code","message"}, {"message"}, {"error"} and RFC 9457 problem details
// (Title, with the detail or what is wrong with each field in Message).
type HTTPError struct {
	StatusCode int
	Status     string
	Code       string
	Message    string
	Title      string
	Body       string
}

func (e *HTTPError) Error() string {
	switch {
	case e.Message != "":
		return "cove: " + e.Status + ": " + e.Message
	case e.Title != "":
		return "cove: " + e.Status + ": " + e.Title
	case e.Body != "":
		return "cove: " + e.Status + ": " + e.Body
	}
	return "cove: " + e.Status
}

// Is maps 404 to [ErrNotFound] and 409 to [ErrConflict].
func (e *HTTPError) Is(target error) bool {
	switch target {
	case ErrNotFound:
		return e.StatusCode == http.StatusNotFound
	case ErrConflict:
		return e.StatusCode == http.StatusConflict
	}
	return false
}

// Client talks to one Cove server. It is safe for concurrent use.
type Client struct {
	baseURL  string
	token    string
	http     *http.Client
	maxBytes int64

	user, pass string
	mu         sync.Mutex // guards pass, jwt and jwtExp
	jwt        string
	jwtExp     time.Time
	// seen is every session token issued, readable without mu so that an
	// error can be scrubbed while another request logs in.
	seen sync.Map
}

// Option configures a Client.
type Option func(*Client)

// WithAPIToken authenticates with a Cove API token (or a session token from
// /api/auth/login); both are sent as a Bearer token. Omit it when Cove's
// authentication is disabled.
func WithAPIToken(token string) Option {
	return func(c *Client) { c.token = token }
}

// WithLogin authenticates as a user: the client logs in, renews the session
// and retries a refused login itself; see docs/usage.md#connecting. It wins
// over [WithAPIToken].
func WithLogin(username, password string) Option {
	return func(c *Client) {
		c.user, c.pass = username, password
		c.remember(password)
	}
}

// WithHTTPClient supplies the HTTP client for every request. The default has
// a 30s timeout and no retry.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

// WithMaxResponseBytes overrides [DefaultMaxResponseBytes].
func WithMaxResponseBytes(n int64) Option {
	return func(c *Client) {
		if n > 0 {
			c.maxBytes = n
		}
	}
}

// NewClient returns a client for the Cove server at baseURL, the server root
// ("http://localhost:5073").
func NewClient(baseURL string, opts ...Option) *Client {
	c := &Client{
		baseURL:  strings.TrimSuffix(baseURL, "/"),
		http:     &http.Client{Timeout: 30 * time.Second},
		maxBytes: DefaultMaxResponseBytes,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// do sends in as JSON (if non-nil) and decodes a JSON response into out.
func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	if in == nil {
		return c.doBody(ctx, method, path, "", nil, out)
	}
	b, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("cove: encode request: %w", err)
	}
	return c.doBody(ctx, method, path, "application/json", b, out)
}

// doBody sends body as contentType and decodes a JSON response into out (if
// non-nil). With a login, a 401 is retried once on a fresh session.
func (c *Client) doBody(ctx context.Context, method, path, contentType string, body []byte, out any) error {
	if method == http.MethodGet {
		path = withNonce(path)
	}
	used := ""
	for attempt := 0; ; attempt++ {
		tok, err := c.bearer(ctx, attempt > 0, used)
		if err != nil {
			return err
		}
		used = tok
		err = c.send(ctx, method, path, contentType, body, tok, out)
		var he *HTTPError
		if attempt == 0 && c.user != "" && errors.As(err, &he) && he.StatusCode == http.StatusUnauthorized {
			continue
		}
		return err
	}
}

// noTimeout, in a context, drops the HTTP client's timeout for a request that
// must not be cut off.
type noTimeout struct{}

func (c *Client) send(ctx context.Context, method, path, contentType string, body []byte, token string, out any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rd)
	if err != nil {
		return fmt.Errorf("cove: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	hc := c.http
	if ctx.Value(noTimeout{}) != nil {
		h := *hc
		h.Timeout = 0
		hc = &h
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("cove: %s %s: %w", method, c.redact(path), c.redactErr(err))
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return c.httpError(resp)
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, c.maxBytes))
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return fmt.Errorf("cove: read response: %w", err)
	}
	if int64(len(b)) > c.maxBytes {
		return fmt.Errorf("cove: response exceeds %d bytes", c.maxBytes)
	}
	if raw, ok := out.(*rawBody); ok {
		*raw = b
		return nil
	}
	if raw, ok := out.(*rawResponse); ok {
		raw.body, raw.contentType = b, resp.Header.Get("Content-Type")
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("cove: decode %s %s: %w", method, c.redact(path), err)
	}
	return nil
}

// rawBody, as do's out, takes the response body as it is.
type rawBody []byte

// rawResponse, as do's out, takes the body and its content type.
type rawResponse struct {
	body        []byte
	contentType string
}

// sessionSkew is how long before a session token's expiry it is replaced.
const sessionSkew = time.Minute

// bearer returns the token to send. With a login it is the session token,
// renewed when near expiry, or when force is set and stale (the token that
// just failed) is still the current one.
func (c *Client) bearer(ctx context.Context, force bool, stale string) (string, error) {
	if c.user == "" {
		return c.token, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jwt != "" && (!force || c.jwt != stale) && time.Now().Before(c.jwtExp.Add(-sessionSkew)) {
		return c.jwt, nil
	}
	var out struct {
		Token string `json:"token"`
	}
	b, _ := json.Marshal(map[string]string{"username": c.user, "password": c.pass})
	// c.mu is held, so the login request must not read c.jwt through redact.
	if err := c.loginLocked(ctx, b, &out); err != nil {
		return "", fmt.Errorf("cove: login: %w", err)
	}
	if out.Token == "" {
		return "", errors.New("cove: login: no token in the response")
	}
	c.jwt, c.jwtExp = out.Token, jwtExpiry(out.Token)
	c.seen.Store(out.Token, struct{}{})
	return c.jwt, nil
}

func (c *Client) sendLocked(ctx context.Context, body []byte, out any) error {
	return c.send(ctx, http.MethodPost, "/api/auth/login", "application/json", body, "", out)
}

// loginWaits are the pauses after a 429 on login: Cove allows about ten
// logins a minute and lets one more in every few seconds.
var loginWaits = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second}

func (c *Client) loginLocked(ctx context.Context, body []byte, out any) error {
	for i := 0; ; i++ {
		err := c.sendLocked(ctx, body, out)
		var he *HTTPError
		if i == len(loginWaits) || !errors.As(err, &he) || he.StatusCode != http.StatusTooManyRequests {
			return err
		}
		t := time.NewTimer(loginWaits[i])
		select {
		case <-ctx.Done():
			t.Stop()
			return err
		case <-t.C:
		}
	}
}

// jwtExpiry reads the exp claim without verifying anything; Cove checks the
// token. An unreadable one is assumed to last ten minutes.
func jwtExpiry(tok string) time.Time {
	parts := strings.Split(tok, ".")
	if len(parts) == 3 {
		if b, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			var claims struct {
				Exp int64 `json:"exp"`
			}
			if json.Unmarshal(b, &claims) == nil && claims.Exp > 0 {
				return time.Unix(claims.Exp, 0)
			}
		}
	}
	return time.Now().Add(10 * time.Minute)
}

// Cove caches GET responses for a second and does not evict on write, so a
// read right after a write can be stale. Every query key varies the cache.
func withNonce(path string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "_cg=" + hex.EncodeToString(b[:])
}

func (c *Client) httpError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	e := &HTTPError{
		StatusCode: resp.StatusCode,
		Status:     resp.Status,
		Body:       c.redact(strings.TrimSpace(string(b))),
	}
	var parsed map[string]any
	if json.Unmarshal(b, &parsed) == nil {
		text := func(keys ...string) string {
			for _, k := range keys {
				if s, _ := parsed[k].(string); s != "" {
					return s
				}
			}
			return ""
		}
		e.Code = text("code")
		e.Message = c.redact(text("message", "error", "detail"))
		if fields, ok := parsed["errors"].(map[string]any); ok && e.Message == "" {
			e.Message = c.redact(fieldErrors(fields))
		}
		e.Title = c.redact(text("title"))
	}
	return e
}

// fieldErrors joins what a validation problem says about each field.
func fieldErrors(fields map[string]any) string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		list, _ := fields[name].([]any)
		for _, m := range list {
			if s, ok := m.(string); ok {
				out = append(out, strings.TrimPrefix(name+": "+s, ": "))
			}
		}
	}
	return strings.Join(out, "; ")
}

// Credentials must never reach an error string, which ends up in logs.
func (c *Client) redact(s string) string {
	for _, secret := range c.secrets() {
		s = strings.ReplaceAll(s, secret, "[REDACTED]")
	}
	return s
}

// secrets lists what to scrub, session tokens included.
func (c *Client) secrets() []string {
	out := []string{c.token} // the password is among c.seen
	c.seen.Range(func(k, _ any) bool {
		out = append(out, k.(string))
		return true
	})
	// A few letters are in every text: scrubbing them would garble it and, by
	// what is missing, give them away. Cove accepts no password that short.
	return slices.DeleteFunc(out, func(s string) bool { return len(s) < 4 })
}

func (c *Client) redactErr(err error) error {
	if red := c.redact(err.Error()); red != err.Error() {
		return &redactedError{msg: red, err: err}
	}
	return err
}

// redactedError hides a credential from the text of err but keeps err in the
// chain, so errors.Is and errors.As still see a timeout or a cancellation.
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }

// Cove appends the caller's token to image URLs it returns.
func stripAccessToken(raw string) string {
	if raw == "" || !strings.Contains(raw, "access_token") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	q := u.Query()
	q.Del("access_token")
	u.RawQuery = q.Encode()
	return u.String()
}
