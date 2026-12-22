package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// DisplayProfile is a segment display profile: the rules that turn segments
// into the spans Cove shows. One without a UserID is shared by everyone.
type DisplayProfile struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	UserID      *int    `json:"userId"`
	IsSystem    bool    `json:"isSystem"` // built in; cannot be deleted
	IsDefault   bool    `json:"isDefault"`
	// Version changes with the rules; [Client.ReplaceDisplayRules] takes it.
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// DisplayProfileCreate is a new display profile of the user's own. Their
// first one becomes their default even without IsDefault.
type DisplayProfileCreate struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	IsDefault   bool   `json:"isDefault"`
}

// DisplayProfileUpdate changes a display profile; nil leaves a field. An
// empty Description clears it.
type DisplayProfileUpdate struct {
	Name        *string
	Description *string
}

// DisplayRule is one rule of a display profile, as Cove returns it.
type DisplayRule struct {
	ID                int       `json:"id"`
	SourceKey         *string   `json:"sourceKey"`
	Kind              *string   `json:"kind"`
	TagID             *int      `json:"tagId"`
	TagName           *string   `json:"tagName"`
	TagCategory       *string   `json:"tagCategory"`
	HostType          *Kind     `json:"hostType"`
	Visible           bool      `json:"visible"`
	MinConfidence     *float64  `json:"minConfidence"`
	MinDurationSec    *float64  `json:"minDurationSec"`
	MergeGapSec       *float64  `json:"mergeGapSec"`
	CollapseToInstant bool      `json:"collapseToInstant"`
	ColorOverride     *string   `json:"colorOverride"`
	Lane              *int      `json:"lane"`
	Priority          *int      `json:"priority"`
	UserID            *int      `json:"userId"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// DisplayRuleCreate says which segments a rule covers and how they show.
// The most specific matching rule decides, then the highest Priority; a
// segment no rule covers shows, joined with those of its tag and source it
// touches or overlaps.
type DisplayRuleCreate struct {
	// The segments covered: every set field must match, and none set covers
	// them all. SourceKey takes the wildcards % and _.
	// **Deleting a tag leaves its rules without one**, covering whatever the
	// other fields allow, so delete those rules first.
	SourceKey   string `json:"sourceKey,omitempty"`
	Kind        string `json:"kind,omitempty"`
	TagID       int    `json:"tagId,omitempty"`
	TagCategory string `json:"tagCategory,omitempty"` // a tag group's name
	HostType    Kind   `json:"hostType,omitempty"`    // only KindVideo

	Hidden bool `json:"-"` // show none of them
	// MinConfidence also hides segments that have no confidence.
	MinConfidence *float64 `json:"minConfidence,omitempty"`
	// MinDurationSec does not hide instants.
	MinDurationSec    *float64 `json:"minDurationSec,omitempty"`
	MergeGapSec       *float64 `json:"mergeGapSec,omitempty"`
	CollapseToInstant bool     `json:"collapseToInstant"`
	// ColorOverride and Lane give way to the tag's own.
	ColorOverride string `json:"colorOverride,omitempty"`
	Lane          *int   `json:"lane,omitempty"`
	Priority      *int   `json:"priority,omitempty"`
}

// MarshalJSON writes Hidden as Cove's visible.
func (r DisplayRuleCreate) MarshalJSON() ([]byte, error) {
	type plain DisplayRuleCreate
	return json.Marshal(struct {
		plain
		Visible bool `json:"visible"`
	}{plain(r), !r.Hidden})
}

// UnmarshalJSON reads what MarshalJSON writes.
func (r *DisplayRuleCreate) UnmarshalJSON(b []byte) error {
	type plain DisplayRuleCreate
	in := struct {
		*plain
		Visible *bool `json:"visible"`
	}{plain: (*plain)(r)}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	r.Hidden = in.Visible != nil && !*in.Visible
	return nil
}

// DisplayRuleDefinition is a rule for [Client.ReplaceDisplayRules]: one the
// profile has when ID is set, else a new one.
type DisplayRuleDefinition struct {
	ID int
	DisplayRuleCreate
}

// MarshalJSON adds the ID to the rule.
func (d DisplayRuleDefinition) MarshalJSON() ([]byte, error) {
	m, err := mergeJSON(d.DisplayRuleCreate, struct {
		ID int `json:"id,omitempty"`
	}{d.ID})
	if err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

// UnmarshalJSON reads what MarshalJSON writes.
func (d *DisplayRuleDefinition) UnmarshalJSON(b []byte) error {
	var in struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	d.ID = in.ID
	return json.Unmarshal(b, &d.DisplayRuleCreate)
}

// Definition is the rule as [Client.ReplaceDisplayRules] takes it back; its
// DisplayRuleCreate is what [Client.UpdateDisplayRule] takes.
func (r DisplayRule) Definition() DisplayRuleDefinition {
	return DisplayRuleDefinition{ID: r.ID, DisplayRuleCreate: DisplayRuleCreate{
		SourceKey: deref(r.SourceKey), Kind: deref(r.Kind), TagID: deref(r.TagID),
		TagCategory: deref(r.TagCategory), HostType: deref(r.HostType), Hidden: !r.Visible,
		MinConfidence: r.MinConfidence, MinDurationSec: r.MinDurationSec, MergeGapSec: r.MergeGapSec,
		CollapseToInstant: r.CollapseToInstant, ColorOverride: deref(r.ColorOverride),
		Lane: r.Lane, Priority: r.Priority,
	}}
}

func deref[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

const displayProfilesPath = "/api/segment-display-profiles"

func displayProfilePath(id int) string { return fmt.Sprintf("%s/%d", displayProfilesPath, id) }

func displayRulePath(profileID, id int) string {
	return fmt.Sprintf("%s/rules/%d", displayProfilePath(profileID), id)
}

// DisplayProfiles returns the shared display profiles and the user's own,
// their own first.
func (c *Client) DisplayProfiles(ctx context.Context) ([]DisplayProfile, error) {
	var out []DisplayProfile
	return out, c.do(ctx, http.MethodGet, displayProfilesPath, nil, &out)
}

// GetDisplayProfile returns one display profile; another user's gives
// [ErrNotFound].
func (c *Client) GetDisplayProfile(ctx context.Context, id int) (*DisplayProfile, error) {
	return itemCall[DisplayProfile](ctx, c, http.MethodGet, displayProfilePath(id), nil)
}

// CreateDisplayProfile adds a display profile without rules, which hides
// nothing.
func (c *Client) CreateDisplayProfile(ctx context.Context, p DisplayProfileCreate) (*DisplayProfile, error) {
	if strings.TrimSpace(p.Name) == "" {
		return nil, errors.New("cove: a display profile needs a name")
	}
	return itemCall[DisplayProfile](ctx, c, http.MethodPost, displayProfilesPath, p)
}

// UpdateDisplayProfile applies u and returns the profile as saved. Cove
// replaces both fields, so the client reads the profile first. A built-in
// profile cannot be renamed: Cove would make another beside it, which cannot
// be deleted.
func (c *Client) UpdateDisplayProfile(ctx context.Context, id int, u DisplayProfileUpdate) (*DisplayProfile, error) {
	if u.Name != nil && strings.TrimSpace(*u.Name) == "" {
		return nil, errors.New("cove: a display profile's name cannot be blank")
	}
	p, err := c.GetDisplayProfile(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.IsSystem && u.Name != nil && *u.Name != p.Name {
		return nil, errors.New("cove: a built-in display profile cannot be renamed")
	}
	body := struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
	}{p.Name, p.Description}
	if u.Name != nil {
		body.Name = *u.Name
	}
	if u.Description != nil {
		body.Description = u.Description
	}
	return itemCall[DisplayProfile](ctx, c, http.MethodPut, displayProfilePath(id), body)
}

// DeleteDisplayProfile deletes a display profile and its rules; a built-in
// one cannot be (403). When it was the default, the user's oldest other
// profile becomes it, else the shared default applies.
func (c *Client) DeleteDisplayProfile(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, displayProfilePath(id), nil, nil)
}

// SetDefaultDisplayProfile makes a profile its owner's default. For a shared
// profile that is **everyone's** who has none of their own.
func (c *Client) SetDefaultDisplayProfile(ctx context.Context, id int) (*DisplayProfile, error) {
	return itemCall[DisplayProfile](ctx, c, http.MethodPut, displayProfilePath(id)+"/default", nil)
}

// DisplayRules returns a profile's rules, highest priority first.
func (c *Client) DisplayRules(ctx context.Context, profileID int) ([]DisplayRule, error) {
	var out []DisplayRule
	return out, c.do(ctx, http.MethodGet, displayProfilePath(profileID)+"/rules", nil, &out)
}

// CreateDisplayRule adds a rule to a profile.
func (c *Client) CreateDisplayRule(ctx context.Context, profileID int, r DisplayRuleCreate) (*DisplayRule, error) {
	return itemCall[DisplayRule](ctx, c, http.MethodPost, displayProfilePath(profileID)+"/rules", r)
}

// CreateDisplayRules adds several rules to a profile, all or none.
func (c *Client) CreateDisplayRules(ctx context.Context, profileID int, rules []DisplayRuleCreate) error {
	if len(rules) == 0 {
		return errors.New("cove: no display rules to add")
	}
	return c.do(ctx, http.MethodPost, displayProfilePath(profileID)+"/rules/bulk", rules, nil)
}

// UpdateDisplayRule replaces a rule whole: what r leaves out is cleared.
// Start from [DisplayRule.Definition] to change one field.
func (c *Client) UpdateDisplayRule(ctx context.Context, profileID, id int, r DisplayRuleCreate) (*DisplayRule, error) {
	return itemCall[DisplayRule](ctx, c, http.MethodPut, displayRulePath(profileID, id), r)
}

// DeleteDisplayRule deletes a rule. The built-in Default profile gets its
// own rule back when none is left.
func (c *Client) DeleteDisplayRule(ctx context.Context, profileID, id int) error {
	return c.do(ctx, http.MethodDelete, displayRulePath(profileID, id), nil, nil)
}

// SavedDisplayRules is what [Client.ReplaceDisplayRules] left.
type SavedDisplayRules struct {
	Profile DisplayProfile `json:"profile"`
	Rules   []DisplayRule  `json:"rules"`
	Changed bool           `json:"changed"`
}

// ReplaceDisplayRules makes rules the whole set of a profile's rules: **one
// whose ID is not there is deleted**. An empty set is refused. version is
// the [DisplayProfile.Version] the rules were read at; if they changed
// since, nothing is saved and the error is [ErrConflict].
func (c *Client) ReplaceDisplayRules(ctx context.Context, profileID, version int, rules []DisplayRuleDefinition) (*SavedDisplayRules, error) {
	if len(rules) == 0 {
		return nil, errors.New("cove: an empty set would delete every rule of the profile; use DeleteDisplayRule")
	}
	return itemCall[SavedDisplayRules](ctx, c, http.MethodPut, displayProfilePath(profileID)+"/rules", map[string]any{
		"expectedVersion": version, "rules": rules,
	})
}

// PreviewDisplayRules returns the spans a video would have under rules,
// saving nothing. Here rules without a Priority rank by their order; in a
// saved profile they all count as 0.
func (c *Client) PreviewDisplayRules(ctx context.Context, videoID int, rules []DisplayRuleCreate) ([]Span, error) {
	if rules == nil {
		rules = []DisplayRuleCreate{}
	}
	var out struct {
		Spans []Span `json:"spans"`
	}
	err := c.do(ctx, http.MethodPost, displayProfilesPath+"/preview", map[string]any{"videoId": videoID, "rules": rules}, &out)
	return out.Spans, err
}
