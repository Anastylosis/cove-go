package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Role is a named set of permissions accounts can have.
type Role struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	IsBuiltin   bool    `json:"isBuiltin"` // cannot be deleted
	IsSystem    bool    `json:"isSystem"`
	Source      string  `json:"source"` // "core", or what added it
	// Permissions are keys as in [Client.Permissions], "videos.*" for all of
	// an area and "*" for everything.
	Permissions []string `json:"permissions"`
	UserCount   int      `json:"userCount"`
}

// Permission is something a [Role] can allow.
type Permission struct {
	Key         string   `json:"key"`
	Category    string   `json:"category"`
	Description string   `json:"description"`
	Dangerous   bool     `json:"dangerous"`
	Implies     []string `json:"implies"`
	Source      string   `json:"source"`
	// GrantToAdminsByDefault says the built-in Admin role starts with it.
	GrantToAdminsByDefault bool `json:"grantToAdminsByDefault"`
}

// Roles returns every role.
func (c *Client) Roles(ctx context.Context) ([]Role, error) {
	var out []Role
	return out, c.do(ctx, http.MethodGet, "/api/roles", nil, &out)
}

// GetRole returns one role by id; a missing id gives [ErrNotFound].
func (c *Client) GetRole(ctx context.Context, id int) (*Role, error) {
	return itemCall[Role](ctx, c, http.MethodGet, fmt.Sprintf("/api/roles/%d", id), nil)
}

// Permissions returns every permission a role can have, extensions' too.
func (c *Client) Permissions(ctx context.Context) ([]Permission, error) {
	var out []Permission
	return out, c.do(ctx, http.MethodGet, "/api/roles/permissions", nil, &out)
}

// RoleCreate is a new role.
type RoleCreate struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Permissions []string `json:"permissions"` // as in [Role.Permissions]
}

// CreateRole creates a role and returns it.
func (c *Client) CreateRole(ctx context.Context, r RoleCreate) (*Role, error) {
	if strings.TrimSpace(r.Name) == "" {
		return nil, errors.New("cove: a role needs a name")
	}
	r.Permissions = append([]string{}, r.Permissions...) // Cove takes no null
	return itemCall[Role](ctx, c, http.MethodPost, "/api/roles", r)
}

// RoleUpdate changes a role; nil leaves a field, and Permissions replaces
// the whole set.
type RoleUpdate struct {
	Description *string  `json:"description,omitempty"`
	Permissions []string `json:"permissions,omitzero"`
}

// UpdateRole applies u and returns the role as saved.
func (c *Client) UpdateRole(ctx context.Context, id int, u RoleUpdate) (*Role, error) {
	return itemCall[Role](ctx, c, http.MethodPut, fmt.Sprintf("/api/roles/%d", id), u)
}

// DeleteRole deletes a role, which its accounts lose; Cove refuses for a
// built-in one.
func (c *Client) DeleteRole(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/roles/%d", id), nil, nil)
}

// Values of a [ContentRule] and an [AccessOverride].
const (
	EffectAllow RuleEffect = "allow"
	EffectDeny  RuleEffect = "deny"

	AppliesToRead   RuleAccess = "read"
	AppliesToWrite  RuleAccess = "write"
	AppliesToDelete RuleAccess = "delete"
	AppliesToAll    RuleAccess = "all"

	ScopeAll        RuleScope = "all"
	ScopeTag        RuleScope = "tag"
	ScopeStudio     RuleScope = "studio"
	ScopeAttribute  RuleScope = "attribute"
	ScopeExpression RuleScope = "expression"
)

// RuleEffect says whether a rule or override allows or denies.
type RuleEffect string

// RuleAccess is the access a rule or override is about.
type RuleAccess string

// RuleScope says how a [ContentRule] picks entities.
type RuleScope string

// ContentRule denies a role some entities of a kind, or, for reading, allows
// some to a role without the permission to read them all. Cove looks at the
// overrides and rules of all of a user's roles together, in this order: a
// denying [AccessOverride], an allowing one, a denying rule, an allowing one;
// without any, the permission decides. Nothing here grants writing or deleting
// without the permission.
type ContentRule struct {
	ID         int        `json:"id"`
	RoleID     int        `json:"roleId"`
	RoleName   string     `json:"roleName"`
	EntityKind Kind       `json:"entityKind"`
	Effect     RuleEffect `json:"effect"`    // allow or deny
	ScopeKind  RuleScope  `json:"scopeKind"` // all, tag, studio, attribute or expression
	// ScopeValue is JSON whose form depends on ScopeKind, as Cove's UI
	// writes it.
	ScopeValue string     `json:"scopeValue"`
	AppliesTo  RuleAccess `json:"appliesTo"` // read, write, delete or all
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// ContentRuleCreate is a new [ContentRule].
type ContentRuleCreate struct {
	RoleID     int        `json:"roleId"`
	EntityKind Kind       `json:"entityKind"`
	Effect     RuleEffect `json:"effect"`
	ScopeKind  RuleScope  `json:"scopeKind"`
	ScopeValue string     `json:"scopeValue"` // "" for [ScopeAll], and only there
	AppliesTo  RuleAccess `json:"appliesTo"`
}

// ContentRuleUpdate changes a rule; nil leaves a field.
type ContentRuleUpdate struct {
	Effect     *RuleEffect `json:"effect,omitempty"`
	ScopeKind  *RuleScope  `json:"scopeKind,omitempty"`
	ScopeValue *string     `json:"scopeValue,omitempty"`
	AppliesTo  *RuleAccess `json:"appliesTo,omitempty"`
}

// ContentRules returns a role's content rules, or every role's when roleID
// is 0.
func (c *Client) ContentRules(ctx context.Context, roleID int) ([]ContentRule, error) {
	var out []ContentRule
	return out, c.do(ctx, http.MethodGet, withQuery("/api/content-rules", roleQuery(roleID)), nil, &out)
}

func roleQuery(roleID int) url.Values {
	v := url.Values{}
	if roleID > 0 {
		v.Set("roleId", strconv.Itoa(roleID))
	}
	return v
}

// CreateContentRule adds a rule to a role. It takes effect at once.
func (c *Client) CreateContentRule(ctx context.Context, r ContentRuleCreate) (*ContentRule, error) {
	if r.ScopeKind != ScopeAll && emptyScope(r.ScopeValue) {
		return nil, errNoScope
	}
	return itemCall[ContentRule](ctx, c, http.MethodPost, "/api/content-rules", r)
}

var errNoScope = errors.New("cove: a content rule needs a ScopeValue unless its scope is all: it would match nothing")

func emptyScope(v string) bool { v = strings.Join(strings.Fields(v), ""); return v == "" || v == "{}" }

// UpdateContentRule applies u and returns the rule as saved. A new ScopeKind
// needs its ScopeValue with it, and an empty ScopeValue goes only with
// [ScopeAll].
func (c *Client) UpdateContentRule(ctx context.Context, id int, u ContentRuleUpdate) (*ContentRule, error) {
	all := u.ScopeKind != nil && *u.ScopeKind == ScopeAll
	if !all && (u.ScopeKind != nil && u.ScopeValue == nil || u.ScopeValue != nil && emptyScope(*u.ScopeValue)) {
		return nil, errNoScope
	}
	if u.ScopeValue != nil && strings.TrimSpace(*u.ScopeValue) == "" {
		empty := "{}" // what Cove makes of a blank one on create, but not here
		u.ScopeValue = &empty
	}
	return itemCall[ContentRule](ctx, c, http.MethodPut, fmt.Sprintf("/api/content-rules/%d", id), u)
}

// DeleteContentRule deletes a rule; a missing one is not an error.
func (c *Client) DeleteContentRule(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/content-rules/%d", id), nil, nil)
}

// AccessOverride allows or denies a role one entity, whatever the content
// rules say; see [ContentRule] for what goes first.
type AccessOverride struct {
	ID         int        `json:"id"`
	RoleID     int        `json:"roleId"`
	RoleName   string     `json:"roleName"`
	EntityKind Kind       `json:"entityKind"`
	EntityID   string     `json:"entityId"`
	Effect     RuleEffect `json:"effect"`    // allow or deny
	AppliesTo  RuleAccess `json:"appliesTo"` // read, write, delete or all
	CreatedAt  time.Time  `json:"createdAt"`
}

// AccessOverrides returns the overrides of a role (0: every role) for a kind
// (empty: every kind).
func (c *Client) AccessOverrides(ctx context.Context, roleID int, kind Kind) ([]AccessOverride, error) {
	v := roleQuery(roleID)
	if kind != "" {
		v.Set("entityKind", string(kind))
	}
	var out []AccessOverride
	return out, c.do(ctx, http.MethodGet, withQuery("/api/content-rules/overrides", v), nil, &out)
}

// AccessOverrideCreate is a new [AccessOverride].
type AccessOverrideCreate struct {
	RoleID     int        `json:"roleId"`
	EntityKind Kind       `json:"entityKind"`
	EntityID   int        `json:"entityId,string"`
	Effect     RuleEffect `json:"effect"`
	AppliesTo  RuleAccess `json:"appliesTo"`
}

// CreateAccessOverride allows or denies a role one entity.
func (c *Client) CreateAccessOverride(ctx context.Context, o AccessOverrideCreate) (*AccessOverride, error) {
	if o.EntityID <= 0 {
		return nil, errors.New("cove: an override needs an entity id")
	}
	return itemCall[AccessOverride](ctx, c, http.MethodPost, "/api/content-rules/overrides", o)
}

// DeleteAccessOverride deletes an override; a missing one is not an error.
func (c *Client) DeleteAccessOverride(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/content-rules/overrides/%d", id), nil, nil)
}

// ShareLink opens some entities, and what they contain, to whoever holds its
// token, without an account. Cove takes none while its anonymous share links
// are turned off.
type ShareLink struct {
	ID          string  `json:"id"`
	CreatedByID *int    `json:"createdByUserId"`
	CreatedBy   *string `json:"createdByUsername"`
	// EntityKind and EntityIDs are what it shares.
	EntityKind  Kind       `json:"entityKind"`
	EntityIDs   []string   `json:"entityIds"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	ViewCount   int        `json:"viewCount"`
	HasPassword bool       `json:"hasPassword"`
	Revoked     bool       `json:"revoked"`
}

// NewShareLink is a share link just made, with its token. Cove takes the
// token, and the password if it has one, in the X-Share-Token and
// X-Share-Password headers.
type NewShareLink struct {
	ShareLink
	Token string `json:"plaintextToken"`
}

// ShareLinkCreate is a new share link.
type ShareLinkCreate struct {
	EntityKind Kind
	EntityIDs  []int
	ExpiresAt  time.Time // zero: never
	Password   string    // optional
}

// MarshalJSON sends the ids as the strings Cove takes.
func (s ShareLinkCreate) MarshalJSON() ([]byte, error) {
	ids := make([]string, len(s.EntityIDs))
	for i, id := range s.EntityIDs {
		ids[i] = strconv.Itoa(id)
	}
	m := map[string]any{"entityKind": s.EntityKind, "entityIds": ids}
	if !s.ExpiresAt.IsZero() {
		m["expiresAt"] = s.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if s.Password != "" {
		m["password"] = s.Password
	}
	return json.Marshal(m)
}

// ShareLinks returns the share links the user made, or everyone's for one
// who may read users.
func (c *Client) ShareLinks(ctx context.Context) ([]ShareLink, error) {
	var out []ShareLink
	return out, c.do(ctx, http.MethodGet, "/api/share-links", nil, &out)
}

// CreateShareLink shares entities of one kind. Keep the token: Cove does not
// show it again. Segments, faces and dynamic groups cannot be shared (403).
func (c *Client) CreateShareLink(ctx context.Context, s ShareLinkCreate) (*NewShareLink, error) {
	if len(s.EntityIDs) == 0 {
		return nil, errors.New("cove: a share link needs entities")
	}
	c.remember(s.Password)
	out, err := itemCall[NewShareLink](ctx, c, http.MethodPost, "/api/share-links", s)
	if err != nil {
		return nil, err
	}
	c.remember(out.Token)
	return out, nil
}

// RevokeShareLink ends a share link. It stays in the list as revoked. A missing
// one is not an error, and neither is another user's, which stays open: only its
// maker, or a user who may read users, can revoke it.
func (c *Client) RevokeShareLink(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/share-links/"+url.PathEscape(id), nil, nil)
}

// AuditOutcome is how something in the audit log ended.
type AuditOutcome string

// Audit outcomes.
const (
	AuditSuccess AuditOutcome = "success"
	AuditFail    AuditOutcome = "fail"
	AuditDeny    AuditOutcome = "deny"
)

// AuditEvent is something done on the server, as its audit log keeps it.
type AuditEvent struct {
	ID            int64        `json:"id"`
	At            time.Time    `json:"occurredAt"`
	ActorID       *int         `json:"actorUserId"`
	ActorUsername *string      `json:"actorUsername"`
	ActorKind     string       `json:"actorKind"` // user, api_token, …
	IP            *string      `json:"ip"`
	UserAgent     *string      `json:"userAgent"`
	Action        string       `json:"action"` // such as "video.delete"
	TargetKind    *string      `json:"targetKind"`
	TargetID      *string      `json:"targetId"`
	Outcome       AuditOutcome `json:"outcome"`
	Detail        *string      `json:"detail"` // JSON
}

// AuditFilter narrows [Client.AuditEvents]. The zero value matches all.
type AuditFilter struct {
	ActionPrefix string // such as "user." for everything done to users
	ActorID      int
	Outcome      AuditOutcome
}

// AuditEvents returns one page (at most 200) of the audit log, newest first, and the total.
func (c *Client) AuditEvents(ctx context.Context, f AuditFilter, o ListOptions) ([]AuditEvent, int, error) {
	v, err := o.values(listRules{max: 200, noSort: true, noQuery: true})
	if err != nil {
		return nil, 0, err
	}
	if f.ActionPrefix != "" {
		v.Set("action", f.ActionPrefix)
	}
	if f.ActorID > 0 {
		v.Set("actor", strconv.Itoa(f.ActorID))
	}
	if f.Outcome != "" {
		v.Set("outcome", string(f.Outcome))
	}
	var p page[AuditEvent]
	if err := c.do(ctx, http.MethodGet, withQuery("/api/audit", v), nil, &p); err != nil {
		return nil, 0, err
	}
	return p.Items, p.TotalCount, nil
}
