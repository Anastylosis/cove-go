package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Setting up an account, one's own password and preferences, and signing in
// through an extension.

// RedeemSetupToken takes over a new server's owner account with the setup
// token Cove printed, or resets the owner's password with one made later, and
// signs in. An empty username keeps the account's. A token no longer valid
// is a 410 [*HTTPError].
func (c *Client) RedeemSetupToken(ctx context.Context, token, username, password string) (*Session, error) {
	return c.redeem(ctx, "/api/auth/setup-token-redeem", token, username, password)
}

// RedeemInvite sets the password of an invited account and signs in as it.
// Give a username when [Invite.UsernameRequired]. A 410 [*HTTPError] means
// the invitation is no longer valid, or only that the username is missing,
// taken or not the one invited: its Message says which.
func (c *Client) RedeemInvite(ctx context.Context, token, username, password string) (*Session, error) {
	return c.redeem(ctx, "/api/auth/invite-redeem", token, username, password)
}

func (c *Client) redeem(ctx context.Context, path, token, username, password string) (*Session, error) {
	if token == "" || password == "" {
		return nil, errors.New("cove: redeeming needs a token and a password")
	}
	c.remember(token, password)
	body := map[string]any{"token": token, "password": password}
	if username != "" {
		body["username"] = username
	}
	return c.session(ctx, path, body)
}

// Invite says what an invitation is for.
type Invite struct {
	Valid            bool      `json:"valid"`
	UsernameRequired bool      `json:"usernameRequired"`
	Username         *string   `json:"username"`
	ExpiresAt        time.Time `json:"expiresAt"`
}

// InviteInfo reads an invitation without redeeming it; one no longer valid
// is a 410 [*HTTPError].
func (c *Client) InviteInfo(ctx context.Context, token string) (*Invite, error) {
	c.remember(token, url.QueryEscape(token))
	return itemCall[Invite](ctx, c, http.MethodGet, "/api/auth/invite-info?token="+url.QueryEscape(token), nil)
}

// ChangePassword changes the signed-in user's password and ends all their
// sessions. A client made [WithLogin] signs in with the new one from then on;
// any other that has the old password must be made again, before its failed
// logins lock the account.
func (c *Client) ChangePassword(ctx context.Context, current, replacement string) error {
	c.remember(current, replacement)
	const path = "/api/auth/change-password"
	in := map[string]string{"currentPassword": current, "newPassword": replacement}
	if c.user == "" {
		return c.do(ctx, http.MethodPost, path, in, nil)
	}
	// Cove ends the session before it answers. The lock keeps other requests
	// from logging in with the old password meanwhile.
	if err := c.lock(ctx); err != nil {
		return err
	}
	defer c.unlock()
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("cove: encode request: %w", err)
	}
	stale := ""
	for attempt := 0; ; attempt++ {
		if stale, err = c.bearerLocked(ctx, attempt > 0, stale); err != nil {
			return err
		}
		err = c.send(ctx, http.MethodPost, path, "application/json", body, stale, nil)
		var he *HTTPError
		if attempt == 0 && errors.As(err, &he) && he.StatusCode == http.StatusUnauthorized {
			continue
		}
		if err == nil {
			c.pass, c.jwt, c.refresh, c.refused = replacement, "", "", nil
		}
		return err
	}
}

// RevokeSessions ends all the signed-in user's sessions; API tokens stay.
// The access tokens of those sessions stop working at once.
func (c *Client) RevokeSessions(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/api/auth/revoke-sessions", nil, nil)
}

// UIPreferences is the web UI's state for one user, as Cove stores it.
// Numbers are [json.Number], so that they go back as they came.
type UIPreferences map[string]any

// UnmarshalJSON keeps the numbers.
func (p *UIPreferences) UnmarshalJSON(b []byte) error {
	return decodeNumbers(b, (*map[string]any)(p))
}

// SetUIPreferences replaces the signed-in user's web UI preferences and
// returns them as saved. What p leaves out is reset, so start from
// [Client.Me].
func (c *Client) SetUIPreferences(ctx context.Context, p UIPreferences) (UIPreferences, error) {
	if p == nil {
		p = UIPreferences{}
	}
	var out UIPreferences
	return out, c.do(ctx, http.MethodPut, "/api/auth/me/ui-preferences", p, &out)
}

// LoginMethod is a way to sign in an extension adds, such as another
// identity provider.
type LoginMethod struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// StartURL begins signing in, LinkStartURL linking an account; both are
	// for a browser.
	StartURL     string  `json:"startUrl"`
	LinkStartURL *string `json:"linkStartUrl"`
	Order        int     `json:"order"`
	ExtensionID  *string `json:"extensionId"`
}

// LoginMethods returns the ways to sign in that extensions add; it needs no
// authentication.
func (c *Client) LoginMethods(ctx context.Context) ([]LoginMethod, error) {
	var out []LoginMethod
	return out, c.do(ctx, http.MethodGet, "/api/auth/external/providers", nil, &out)
}

// RedeemLoginCode trades the code a [LoginMethod] ended with for a session.
// Cove ties the code to a cookie of the browser that began, so a client needs
// that cookie in its jar.
func (c *Client) RedeemLoginCode(ctx context.Context, code string) (*Session, error) {
	c.remember(code)
	return c.session(ctx, "/api/auth/external/redeem", map[string]string{"code": code})
}

// ExternalLink is an outside identity an account can sign in with.
type ExternalLink struct {
	ID            int        `json:"id"`
	UserID        int        `json:"userId"`
	ExtensionID   string     `json:"extensionId"`
	ProviderID    string     `json:"providerId"`
	ProviderLabel string     `json:"providerLabel"`
	AccountLabel  *string    `json:"accountLabel"`
	CreatedAt     time.Time  `json:"createdAt"`
	LastUsedAt    *time.Time `json:"lastUsedAt"`
}

// PendingExternalLink is an identity waiting to be linked.
type PendingExternalLink struct {
	ProviderLabel string  `json:"providerLabel"`
	AccountLabel  *string `json:"accountLabel"`
}

// ExternalLinks returns the signed-in user's outside identities.
func (c *Client) ExternalLinks(ctx context.Context) ([]ExternalLink, error) {
	var out []ExternalLink
	return out, c.do(ctx, http.MethodGet, "/api/auth/external/links", nil, &out)
}

// PreviewExternalLink says which identity a linking code is for, before
// [Client.ConfirmExternalLink]. As with [Client.RedeemLoginCode], the code
// belongs to one browser.
func (c *Client) PreviewExternalLink(ctx context.Context, code string) (*PendingExternalLink, error) {
	c.remember(code)
	return itemCall[PendingExternalLink](ctx, c, http.MethodPost, "/api/auth/external/links/preview", map[string]string{"code": code})
}

// ConfirmExternalLink links the identity to the signed-in user; one another
// account has gives [ErrConflict].
func (c *Client) ConfirmExternalLink(ctx context.Context, code string) (*ExternalLink, error) {
	c.remember(code)
	return itemCall[ExternalLink](ctx, c, http.MethodPost, "/api/auth/external/links/confirm", map[string]string{"code": code})
}

// CancelExternalLink drops a linking code unused.
func (c *Client) CancelExternalLink(ctx context.Context, code string) error {
	c.remember(code)
	return c.do(ctx, http.MethodPost, "/api/auth/external/links/cancel", map[string]string{"code": code}, nil)
}

// RemoveExternalLink takes an outside identity off the signed-in user.
func (c *Client) RemoveExternalLink(ctx context.Context, linkID int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/auth/external/links/%d", linkID), nil, nil)
}
