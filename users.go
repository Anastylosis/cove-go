package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Cove 1.9.0 answers most refusals of the calls that change users, roles and
// content rules with a bare 500 [*HTTPError]: a missing id, a name in use, a
// short password, an unknown role or permission, a protected account. Only its
// log says which.

// User is an account on the server.
type User struct {
	ID                 int        `json:"id"`
	Username           string     `json:"username"`
	DisplayName        *string    `json:"displayName"`
	Email              *string    `json:"email"`
	IsActive           bool       `json:"isActive"`
	IsLocked           bool       `json:"isLocked"` // after too many failed logins
	IsSystem           bool       `json:"isSystem"` // the owner
	MustChangePassword bool       `json:"mustChangePassword"`
	HasPassword        bool       `json:"hasPassword"`
	LastLoginAt        *time.Time `json:"lastLoginAt"`
	LastLoginIP        *string    `json:"lastLoginIp"`
	CreatedAt          time.Time  `json:"createdAt"`
	Roles              []string   `json:"roles"` // by name
	// UIPreferences is the web UI's own state, as Cove stores it.
	UIPreferences UIPreferences `json:"uiPreferences"`
}

// UserCreate is a new account. Empty fields are not sent.
type UserCreate struct {
	Username           string   `json:"username"`
	Password           string   `json:"password"` // 8 to 200 characters
	DisplayName        string   `json:"displayName,omitempty"`
	Email              string   `json:"email,omitempty"`
	Roles              []string `json:"roles,omitempty"` // by name
	MustChangePassword bool     `json:"mustChangePassword,omitempty"`
}

// UserUpdate changes an account; nil leaves a field, and a pointer to ""
// empties the display name or email.
type UserUpdate struct {
	DisplayName        *string `json:"displayName,omitempty"`
	Email              *string `json:"email,omitempty"`
	IsActive           *bool   `json:"isActive,omitempty"`
	MustChangePassword *bool   `json:"mustChangePassword,omitempty"`
}

// Users returns every account.
func (c *Client) Users(ctx context.Context) ([]User, error) {
	var out []User
	return out, c.do(ctx, http.MethodGet, "/api/users", nil, &out)
}

// GetUser returns one account by id; a missing id gives [ErrNotFound].
func (c *Client) GetUser(ctx context.Context, id int) (*User, error) {
	return itemCall[User](ctx, c, http.MethodGet, userPath(id, ""), nil)
}

// CreateUser creates an account and returns it. When a role does not exist
// Cove fails (500) but has made the account already, without roles.
func (c *Client) CreateUser(ctx context.Context, u UserCreate) (*User, error) {
	if strings.TrimSpace(u.Username) == "" || u.Password == "" {
		return nil, errors.New("cove: a user needs a name and a password")
	}
	c.remember(u.Password)
	return itemCall[User](ctx, c, http.MethodPost, "/api/users", u)
}

// UpdateUser applies u and returns the account as saved. Cove refuses to
// disable the owner.
func (c *Client) UpdateUser(ctx context.Context, id int, u UserUpdate) (*User, error) {
	return itemCall[User](ctx, c, http.MethodPut, userPath(id, ""), u)
}

// DeleteUser deletes an account and what is kept per user for it. Cove
// refuses to delete the owner.
func (c *Client) DeleteUser(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, userPath(id, ""), nil, nil)
}

// SetUserRoles replaces an account's roles, by name, and returns it. None is
// refused: see [Client.ClearUserRoles]. Cove lets the owner lose their role.
func (c *Client) SetUserRoles(ctx context.Context, id int, roles ...string) (*User, error) {
	if len(roles) == 0 {
		return nil, errors.New("cove: no roles named; ClearUserRoles takes them all away")
	}
	return c.setRoles(ctx, id, roles)
}

// ClearUserRoles takes every role from an account, which can then do nothing.
func (c *Client) ClearUserRoles(ctx context.Context, id int) (*User, error) {
	return c.setRoles(ctx, id, []string{})
}

func (c *Client) setRoles(ctx context.Context, id int, roles []string) (*User, error) {
	u, err := c.postRoles(ctx, id, roles)
	if err == nil && u.ID == 0 { // Cove answers a missing account with nothing
		return nil, fmt.Errorf("cove: user %d: %w", id, ErrNotFound)
	}
	return u, err
}

func (c *Client) postRoles(ctx context.Context, id int, roles []string) (*User, error) {
	return itemCall[User](ctx, c, http.MethodPost, userPath(id, "/roles"), map[string][]string{"roles": roles})
}

// SetUserPassword sets another account's password; [Client.ChangePassword]
// is for one's own. Clients that sign in with the old password must be made
// again. The user no longer has to change it at the next sign-in.
func (c *Client) SetUserPassword(ctx context.Context, id int, password string) error {
	c.remember(password)
	return c.do(ctx, http.MethodPost, userPath(id, "/password"), map[string]string{"newPassword": password}, nil)
}

// UnlockUser lifts the lock that failed logins put on an account; a missing
// one is not an error.
func (c *Client) UnlockUser(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodPost, userPath(id, "/unlock"), nil, nil)
}

// UserInvite lets whoever holds it set the password of an account.
type UserInvite struct {
	Token string `json:"token"`
	// URL is Cove's page to redeem it, with the token, at the address this
	// client uses for the server.
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// InviteCreate is an invitation for someone without an account. Without a
// Username they choose one.
type InviteCreate struct {
	Username    string   `json:"username,omitempty"`
	DisplayName string   `json:"displayName,omitempty"`
	Email       string   `json:"email,omitempty"`
	Roles       []string `json:"roles,omitempty"` // by name
}

// CreateInvite invites someone new; redeeming it creates the account. Cove
// does not send the invitation: pass on its URL.
func (c *Client) CreateInvite(ctx context.Context, i InviteCreate) (*UserInvite, error) {
	return c.invite(ctx, "/api/users/invite", i)
}

// InviteUser makes an invitation for an existing account to set its password.
// Redeeming it also enables and unlocks the account.
func (c *Client) InviteUser(ctx context.Context, id int) (*UserInvite, error) {
	return c.invite(ctx, userPath(id, "/invite"), nil)
}

func (c *Client) invite(ctx context.Context, path string, body any) (*UserInvite, error) {
	out, err := itemCall[UserInvite](ctx, c, http.MethodPost, path, body)
	if err != nil {
		return nil, err
	}
	c.remember(out.Token)
	return out, nil
}

// UserExternalLinks returns the outside identities an account can sign in
// with.
func (c *Client) UserExternalLinks(ctx context.Context, id int) ([]ExternalLink, error) {
	var out []ExternalLink
	return out, c.do(ctx, http.MethodGet, userPath(id, "/external-links"), nil, &out)
}

// RemoveUserExternalLink takes an outside identity off an account.
func (c *Client) RemoveUserExternalLink(ctx context.Context, id, linkID int) error {
	return c.do(ctx, http.MethodDelete, userPath(id, fmt.Sprintf("/external-links/%d", linkID)), nil, nil)
}

func userPath(id int, rest string) string { return fmt.Sprintf("/api/users/%d%s", id, rest) }
