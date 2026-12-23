package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Session is a signed-in session: a short-lived access token for
// [WithAPIToken] and a refresh token to renew it.
type Session struct {
	Token          string    `json:"token"`
	RefreshToken   string    `json:"refreshToken"`
	AccessExpires  time.Time `json:"accessExpires"`
	RefreshExpires time.Time `json:"refreshExpires"`
	Username       string    `json:"username"`
}

// UnmarshalJSON also reads the answer to a renewal, which names the user in
// another place.
func (s *Session) UnmarshalJSON(b []byte) error {
	type plain Session
	var in struct {
		plain
		User struct {
			Username string `json:"username"`
		} `json:"user"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	*s = Session(in.plain)
	if s.Username == "" {
		s.Username = in.User.Username
	}
	return nil
}

func (c *Client) remember(secrets ...string) {
	for _, s := range secrets {
		if s != "" {
			c.seen.Store(s, struct{}{})
		}
	}
}

func (c *Client) session(ctx context.Context, path string, body any) (*Session, error) {
	var s Session
	if err := c.do(ctx, http.MethodPost, path, body, &s); err != nil {
		return nil, err
	}
	c.remember(s.Token, s.RefreshToken)
	return &s, nil
}

// Login signs in as a user and returns the session, for a program that
// manages sessions itself; [WithLogin] does it all for a client. Cove allows
// ten requests for a session in 15 seconds from one address.
func (c *Client) Login(ctx context.Context, username, password string) (*Session, error) {
	c.remember(password)
	return c.session(ctx, "/api/auth/login", map[string]string{"username": username, "password": password})
}

// RefreshSession trades a refresh token for a new session. Cove rotates the
// refresh token and ends the old access token at once, so give the new one to a
// new client. Using a refresh token twice is [ErrConflict] in the first 10
// seconds; later it is a 401 [*HTTPError] and ends the new session as well.
func (c *Client) RefreshSession(ctx context.Context, refreshToken string) (*Session, error) {
	if refreshToken == "" {
		return nil, errors.New("cove: no refresh token")
	}
	c.remember(refreshToken)
	return c.session(ctx, "/api/auth/refresh", map[string]string{"refreshToken": refreshToken})
}

// Logout ends the session the refresh token belongs to.
func (c *Client) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return errors.New("cove: no refresh token")
	}
	c.remember(refreshToken)
	return c.do(ctx, http.MethodPost, "/api/auth/logout", map[string]string{"refreshToken": refreshToken}, nil)
}

// BootstrapStatus is how far a server is set up.
type BootstrapStatus struct {
	OwnerExists   bool `json:"ownerExists"`
	AuthEnabled   bool `json:"authEnabled"`
	HasSetupToken bool `json:"hasSetupToken"`
}

// BootstrapStatus reports whether the server has an owner yet; it needs no
// authentication.
func (c *Client) BootstrapStatus(ctx context.Context) (*BootstrapStatus, error) {
	var out BootstrapStatus
	if err := c.do(ctx, http.MethodGet, "/api/auth/bootstrap-status", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// BootstrapOwner creates the owner of a server that has none and signs in as
// them. A server with an owner gives [ErrConflict]; one that wants a setup
// token answers 403.
func (c *Client) BootstrapOwner(ctx context.Context, username, password string) (*Session, error) {
	c.remember(password)
	return c.session(ctx, "/api/auth/bootstrap-owner", map[string]string{"username": username, "password": password})
}

// Me is who the client is signed in as and what it may do.
type Me struct {
	User        MeUser   `json:"user"`
	Permissions []string `json:"permissions"`
	// ReadGrantedEntityKinds are kinds readable only in part, by grant.
	ReadGrantedEntityKinds []string `json:"readGrantedEntityKinds"`
}

// MeUser is the account, token or share link behind a client.
type MeUser struct {
	ID          string   `json:"id"`
	Username    string   `json:"username"`
	Roles       []string `json:"roles"`
	Kind        string   `json:"kind"` // user, apiToken, shareLink or system
	IsSystem    bool     `json:"isSystem"`
	HasPassword bool     `json:"hasPassword"`
	// UIPreferences is the web UI's own state, as Cove stores it.
	UIPreferences UIPreferences `json:"uiPreferences"`
}

// Me returns who the client is signed in as.
func (c *Client) Me(ctx context.Context) (*Me, error) {
	var out Me
	if err := c.do(ctx, http.MethodGet, "/api/auth/me", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// APIToken is an API token of the signed-in user. Cove shows the secret only
// once, when it is made.
type APIToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"` // the secret's first characters
	Scope      []string   `json:"scope"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	ExpiresAt  *time.Time `json:"expiresAt"`
}

// NewAPIToken is a token just made, with its secret.
type NewAPIToken struct {
	APIToken
	Secret string `json:"plaintextToken"`
}

// APITokens returns the signed-in user's API tokens.
func (c *Client) APITokens(ctx context.Context) ([]APIToken, error) {
	var out []APIToken
	return out, c.do(ctx, http.MethodGet, "/api/apitokens", nil, &out)
}

// APITokenCreate is a new API token.
type APITokenCreate struct {
	Name      string
	Scope     []string  // permissions it is limited to; nil: all the user's
	ExpiresAt time.Time // zero: never
}

// CreateAPIToken makes an API token for the signed-in user. Keep the secret:
// Cove does not show it again.
func (c *Client) CreateAPIToken(ctx context.Context, t APITokenCreate) (*NewAPIToken, error) {
	body := map[string]any{"name": t.Name}
	if t.Scope != nil {
		body["scope"] = t.Scope
	}
	if !t.ExpiresAt.IsZero() {
		body["expiresAt"] = t.ExpiresAt.UTC().Format(time.RFC3339)
	}
	var out NewAPIToken
	if err := c.do(ctx, http.MethodPost, "/api/apitokens", body, &out); err != nil {
		return nil, err
	}
	c.remember(out.Secret)
	return &out, nil
}

// RevokeAPIToken revokes one of the signed-in user's API tokens.
func (c *Client) RevokeAPIToken(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/apitokens/"+url.PathEscape(id), nil, nil)
}

// LogEntry is one line of Cove's log.
type LogEntry struct {
	Timestamp   time.Time   `json:"timestamp"`
	Level       LogSeverity `json:"level"`
	Message     string      `json:"message"`
	Exception   *string     `json:"exception"`
	Category    *string     `json:"category"`
	JobID       *string     `json:"jobId"`
	JobType     *string     `json:"jobType"`
	OperationID *string     `json:"operationId"`
}

// Logs returns Cove's recent log lines, newest last, at most limit (Cove's
// default, 200, when not positive): those of exactly this severity, or all
// when it is "".
func (c *Client) Logs(ctx context.Context, level LogSeverity, limit int) ([]LogEntry, error) {
	v := url.Values{}
	if level != "" {
		if inLog[level] == "" {
			return nil, fmt.Errorf("cove: unknown log severity %q", level)
		}
		v.Set("level", inLog[level])
	}
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	var out []LogEntry
	if err := c.do(ctx, http.MethodGet, withQuery("/api/logs", v), nil, &out); err != nil {
		return nil, err
	}
	for i, e := range out {
		for sev, name := range inLog {
			if string(e.Level) == name {
				out[i].Level = sev
			}
		}
	}
	return out, nil
}

// Health checks that Cove is up and reaches its database; a server that does
// not answers 503, an [*HTTPError] that [IsRetryable] accepts. It needs no
// authentication.
func (c *Client) Health(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "/health", nil, nil)
}

// SearchGroup holds the matches of one kind.
type SearchGroup struct {
	Type  Kind         `json:"type"`
	Items []SearchItem `json:"items"`
}

// SearchItem is one match.
type SearchItem struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"`
	Subtitle *string `json:"subtitle"`
}

// SearchResults are the matches of [Client.Search], by kind.
type SearchResults struct {
	Groups []SearchGroup `json:"groups"`
	// FailedTypes are kinds whose search failed; the others still answered.
	FailedTypes []string `json:"failedTypes"`
}

// Search runs Cove's global search box: up to perType matches (1 to 25;
// Cove's default, 8, when not positive) of each kind. A query shorter than
// two characters matches nothing.
func (c *Client) Search(ctx context.Context, q string, perType int) (*SearchResults, error) {
	v := url.Values{"q": {q}}
	if perType > 0 {
		v.Set("perType", strconv.Itoa(perType))
	}
	var out SearchResults
	if err := c.do(ctx, http.MethodGet, withQuery("/api/search/global", v), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
