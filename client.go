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
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TestedCoveVersion is the Cove release this package is tested against.
const TestedCoveVersion = "1.8.0"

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

// HTTPError is a non-2xx response. Cove answers in three shapes:
// {"code","message"}, {"message"} and RFC 9457 problem details (Title).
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
}

// Option configures a Client.
type Option func(*Client)

// WithAPIToken authenticates with a Cove API token (or a session token from
// /api/auth/login); both are sent as a Bearer token. Omit it when Cove's
// authentication is disabled.
func WithAPIToken(token string) Option {
	return func(c *Client) { c.token = token }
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
	return c.doBody(ctx, method, path, "application/json", bytes.NewReader(b), out)
}

// doBody sends body as contentType and decodes a JSON response into out (if
// non-nil).
func (c *Client) doBody(ctx context.Context, method, path, contentType string, body io.Reader, out any) error {
	if method == http.MethodGet {
		path = withNonce(path)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("cove: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cove: %s %s: %w", method, path, c.redactErr(err))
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
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("cove: decode %s %s: %w", method, path, err)
	}
	return nil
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
	var parsed struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Title   string `json:"title"`
	}
	if json.Unmarshal(b, &parsed) == nil {
		e.Code = parsed.Code
		e.Message = c.redact(parsed.Message)
		e.Title = c.redact(parsed.Title)
	}
	return e
}

// The token must never reach an error string, which ends up in logs.
func (c *Client) redact(s string) string {
	if c.token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.token, "[REDACTED]")
}

func (c *Client) redactErr(err error) error {
	if c.token == "" || !strings.Contains(err.Error(), c.token) {
		return err
	}
	return errors.New(c.redact(err.Error()))
}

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
