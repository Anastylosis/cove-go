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
	"unicode/utf16"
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

// Is maps 404 to [ErrNotFound], 409 to [ErrConflict] and 501, for a missing
// extension, to [errors.ErrUnsupported].
func (e *HTTPError) Is(target error) bool {
	switch target {
	case ErrNotFound:
		return e.StatusCode == http.StatusNotFound
	case ErrConflict:
		return e.StatusCode == http.StatusConflict
	case errors.ErrUnsupported:
		return e.StatusCode == http.StatusNotImplemented
	}
	return false
}

// Client talks to one Cove server. It is safe for concurrent use.
type Client struct {
	baseURL  string
	token    string
	http     *http.Client
	maxBytes int64

	user    string
	sess    chan struct{} // held to use what follows; see lock
	pass    string
	jwt     string
	refresh string
	renewAt time.Time
	spent   []string // the tokens of the session before
	// refused is Cove's answer to the last login, kept until refusedTill.
	refused     error
	refusedTill time.Time
	// seen is every secret sent or received, readable without the lock so that
	// an error can be scrubbed while another request logs in.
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
// a 30s timeout and no retry. Without a CheckRedirect of its own it gets the
// client's, which follows only reads that stay on the same server: see
// docs/usage.md#bring-your-own-http-client.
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
		sess:     make(chan struct{}, 1),
	}
	for _, o := range opts {
		o(c)
	}
	if c.http.CheckRedirect == nil {
		h := *c.http
		h.CheckRedirect = sameHostReads
		c.http = &h
	}
	return c
}

// sameHostReads stops at a redirect that is not a read on the same server. Go
// would repeat a write as a GET, which succeeds having done nothing, or send
// its body, passwords included, to another host; and it takes the token along
// to another port, or from https to http.
func sameHostReads(req *http.Request, via []*http.Request) error {
	first := via[0]
	if (first.Method != http.MethodGet && first.Method != http.MethodHead) || !sameServer(first.URL, req.URL) || len(via) >= 10 {
		return http.ErrUseLastResponse
	}
	return nil
}

// sameServer allows the step from http to https on their usual ports.
func sameServer(from, to *url.URL) bool {
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		return map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	if !strings.EqualFold(from.Hostname(), to.Hostname()) {
		return false
	}
	return from.Scheme == to.Scheme && port(from) == port(to) ||
		from.Scheme == "http" && to.Scheme == "https" && port(from) == "80" && port(to) == "443"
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
// non-nil). With a login, a 401 is retried once on a fresh session, except
// where Cove wants none.
func (c *Client) doBody(ctx context.Context, method, path, contentType string, body []byte, out any) error {
	if method == http.MethodGet {
		path = withNonce(path)
	}
	return c.authed(ctx, path, func(token string) error {
		return c.send(ctx, method, path, contentType, body, token, out)
	})
}

// authed runs send with the token to use for path, and once more on a fresh
// session if a login's token is refused.
func (c *Client) authed(ctx context.Context, path string, send func(token string) error) error {
	if c.user != "" && anonymous(path) {
		return send("")
	}
	used := ""
	for attempt := 0; ; attempt++ {
		tok, err := c.bearer(ctx, attempt > 0, used)
		if err != nil {
			return err
		}
		used = tok
		err = send(tok)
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
	h := http.Header{"Accept": {"application/json"}}
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	resp, err := c.request(ctx, method, path, h, body, token)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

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

// climbs reports whether path has a "." or ".." segment, which would make
// Cove run another call than the one meant.
func climbs(path string) bool {
	path, _, _ = strings.Cut(path, "?")
	for s := range strings.SplitSeq(path, "/") {
		if s == "." || s == ".." {
			return true
		}
	}
	return false
}

// request sends one request and returns an answer of success, its body to be
// closed by the caller.
func (c *Client) request(ctx context.Context, method, path string, h http.Header, body []byte, token string) (*http.Response, error) {
	if climbs(path) {
		return nil, errors.New(`cove: "." and ".." cannot be an id or a name`)
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rd)
	if err != nil {
		return nil, fmt.Errorf("cove: %w", err)
	}
	req.Header = h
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
		return nil, fmt.Errorf("cove: %s %s: %w", method, c.redact(path), c.redactErr(err))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer func() { _ = resp.Body.Close() }()
		return nil, c.httpError(resp)
	}
	return resp, nil
}

// rawBody, as do's out, takes the response body as it is.
type rawBody []byte

// rawResponse, as do's out, takes the body and its content type.
type rawResponse struct {
	body        []byte
	contentType string
}

// anonymous reports whether Cove answers path without credentials. A client
// that logs in must not do so first: there may be no account yet, or the
// login may be what fails.
func anonymous(path string) bool {
	path, _, _ = strings.Cut(path, "?")
	switch path {
	case "/health", "/api/system/status", "/api/https/ca.crt",
		"/api/auth/login", "/api/auth/refresh", "/api/auth/bootstrap-status", "/api/auth/bootstrap-owner",
		"/api/auth/setup-token-redeem", "/api/auth/invite-redeem", "/api/auth/invite-info",
		"/api/auth/external/providers", "/api/auth/external/redeem":
		return true
	}
	return false
}

// lock waits for the session's fields, or for ctx to end.
func (c *Client) lock(ctx context.Context) error {
	select {
	case c.sess <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("cove: login: %w", ctx.Err())
	}
}

func (c *Client) unlock() { <-c.sess }

// refusalWait is how long a refused login is not tried again. Cove locks an
// account for 15 minutes after 8 of them, for every client using it.
const refusalWait = 15 * time.Minute

// bearer returns the token to send. With a login it is the session token,
// renewed when near expiry, or when force is set and stale (the token that
// just failed) is still the current one.
func (c *Client) bearer(ctx context.Context, force bool, stale string) (string, error) {
	if c.user == "" {
		return c.token, nil
	}
	if err := c.lock(ctx); err != nil {
		return "", err
	}
	defer c.unlock()
	return c.bearerLocked(ctx, force, stale)
}

func (c *Client) bearerLocked(ctx context.Context, force bool, stale string) (string, error) {
	failed := force && c.jwt == stale
	if c.jwt != "" && !failed && time.Now().Before(c.renewAt) {
		return c.jwt, nil
	}
	// Renewing keeps one session; logging in would leave the old one behind.
	if c.refresh != "" && !failed {
		body, _ := json.Marshal(map[string]string{"refreshToken": c.refresh})
		var he *HTTPError
		switch err := c.startSession(ctx, "/api/auth/refresh", body); {
		case err == nil:
			return c.jwt, nil
		case !errors.As(err, &he) || he.StatusCode >= 500:
			return "", fmt.Errorf("cove: renew session: %w", err)
		}
	}
	c.jwt, c.refresh = "", ""
	if c.refused != nil && time.Now().Before(c.refusedTill) {
		return "", c.refused
	}
	body, _ := json.Marshal(map[string]string{"username": c.user, "password": c.pass})
	err := c.startSession(ctx, "/api/auth/login", body)
	if err != nil {
		err = fmt.Errorf("cove: login: %w", err)
		var he *HTTPError
		if errors.As(err, &he) && he.StatusCode == http.StatusUnauthorized {
			c.refused, c.refusedTill = err, time.Now().Add(refusalWait)
		}
		return "", err
	}
	c.refused = nil
	return c.jwt, nil
}

// loginWaits are the pauses after a 429 on login: Cove allows ten requests
// for a session in 15 seconds from one address.
var loginWaits = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second}

// startSession logs in or renews and keeps the session. The lock is held.
func (c *Client) startSession(ctx context.Context, path string, body []byte) error {
	var out Session
	for i := 0; ; i++ {
		err := c.send(ctx, http.MethodPost, path, "application/json", body, "", &out)
		if err == nil {
			break
		}
		var he *HTTPError
		if i == len(loginWaits) || !errors.As(err, &he) || he.StatusCode != http.StatusTooManyRequests {
			return err
		}
		t := time.NewTimer(loginWaits[i])
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
	if out.Token == "" {
		return errors.New("no token in the response")
	}
	// Keep the last session's tokens too, for requests still under way.
	for _, old := range c.spent {
		c.seen.Delete(old)
	}
	c.spent = []string{c.jwt, c.refresh}
	c.remember(out.Token, out.RefreshToken)
	c.jwt, c.refresh = out.Token, out.RefreshToken
	life := jwtLife(out.Token)
	c.renewAt = time.Now().Add(life - min(time.Minute, life/4))
	return nil
}

// jwtLife reads how long a token lasts from its claims, by the server's clock
// alone; Cove checks the token. An unreadable one is taken to last ten minutes.
func jwtLife(tok string) time.Duration {
	if parts := strings.Split(tok, "."); len(parts) == 3 {
		if b, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			var claims struct {
				Iat int64 `json:"iat"`
				Exp int64 `json:"exp"`
			}
			if json.Unmarshal(b, &claims) == nil && claims.Iat > 0 && claims.Exp > claims.Iat {
				return time.Duration(claims.Exp-claims.Iat) * time.Second
			}
		}
	}
	return 10 * time.Minute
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
	// Scrub before cutting, so that the cut cannot split a secret.
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16*maxErrorBody))
	text := c.redact(strings.TrimSpace(string(b)))
	e := &HTTPError{
		StatusCode: resp.StatusCode,
		Status:     resp.Status,
		Body:       text[:min(len(text), maxErrorBody)],
	}
	if to := resp.Header.Get("Location"); to != "" && resp.StatusCode/100 == 3 {
		e.Message = c.redact("redirected to " + to + "; use the address it leads to")
		return e
	}
	var parsed map[string]any
	if json.Unmarshal(b, &parsed) == nil {
		field := func(keys ...string) string {
			for _, k := range keys {
				if s, _ := parsed[k].(string); s != "" {
					return s
				}
			}
			return ""
		}
		e.Code = field("code")
		e.Message = c.redact(field("message", "error", "detail"))
		if fields, ok := parsed["errors"].(map[string]any); ok && e.Message == "" {
			e.Message = c.redact(fieldErrors(fields))
		}
		e.Title = c.redact(field("title"))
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
	// An answer may quote a secret as JSON, by Go's rules or by .NET's.
	for _, s := range out {
		if b, err := json.Marshal(s); err == nil {
			out = append(out, strings.Trim(string(b), `"`))
		}
		out = append(out, dotnetEscape(s))
	}
	// A few letters are in every text: scrubbing them would garble it and, by
	// what is missing, give them away. Cove accepts no password that short.
	return slices.DeleteFunc(out, func(s string) bool { return len(s) < 4 })
}

// dotnetEscape writes s as Cove's JSON encoder does inside a string.
func dotnetEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r < 0x20 || r > 0x7e || strings.ContainsRune("\"&'+<>`", r):
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&b, `\u%04X`, u)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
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
