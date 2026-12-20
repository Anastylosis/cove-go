package cove

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// TagGroup groups tags for display: a tag belongs to at most one.
type TagGroup struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Color       *string   `json:"color"`
	SortOrder   int       `json:"sortOrder"`
	TagCount    int       `json:"tagCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// TagGroupCreate is a new tag group. Empty fields are not sent; Color is a
// CSS hex colour such as "#336699".
type TagGroupCreate struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Color       string `json:"color,omitempty"`
	SortOrder   *int   `json:"sortOrder,omitempty"`
}

// TagGroupUpdate changes a tag group: nil leaves a field, blank strings are
// refused and clearing goes through [Client.ClearTagGroupFields].
type TagGroupUpdate struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
	SortOrder   *int    `json:"sortOrder,omitempty"`
}

// TagGroupField names a field [Client.ClearTagGroupFields] can empty.
type TagGroupField string

// Clearable tag group fields.
const (
	TagGroupFieldDescription TagGroupField = "description"
	TagGroupFieldColor       TagGroupField = "color"
)

// TagGroups returns every tag group, in display order.
func (c *Client) TagGroups(ctx context.Context) ([]TagGroup, error) {
	var out []TagGroup
	return out, c.do(ctx, http.MethodGet, "/api/taggroups", nil, &out)
}

// GetTagGroup returns one tag group; a missing id gives [ErrNotFound].
func (c *Client) GetTagGroup(ctx context.Context, id int) (*TagGroup, error) {
	var out TagGroup
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/taggroups/%d", id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateTagGroup creates a tag group. A name already taken gives
// [ErrConflict].
func (c *Client) CreateTagGroup(ctx context.Context, g TagGroupCreate) (*TagGroup, error) {
	var out TagGroup
	if err := c.do(ctx, http.MethodPost, "/api/taggroups", g, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateTagGroup applies u and returns the group as saved.
func (c *Client) UpdateTagGroup(ctx context.Context, id int, u TagGroupUpdate) (*TagGroup, error) {
	if err := refuseBlank("ClearTagGroupFields", map[string]*string{"name": u.Name, "description": u.Description, "color": u.Color}); err != nil {
		return nil, err
	}
	return c.putTagGroup(ctx, id, u)
}

// ClearTagGroupFields empties the named fields in one request. Cove has no
// clearFields for tag groups; a blank value clears.
func (c *Client) ClearTagGroupFields(ctx context.Context, id int, fields ...TagGroupField) (*TagGroup, error) {
	body := map[string]string{}
	for _, f := range fields {
		if f != TagGroupFieldDescription && f != TagGroupFieldColor {
			return nil, fmt.Errorf("cove: cannot clear tag group field %q", f)
		}
		body[string(f)] = ""
	}
	return c.putTagGroup(ctx, id, body)
}

func (c *Client) putTagGroup(ctx context.Context, id int, body any) (*TagGroup, error) {
	var out TagGroup
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/taggroups/%d", id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteTagGroup deletes a tag group; its tags stay, ungrouped.
func (c *Client) DeleteTagGroup(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/taggroups/%d", id), nil, nil)
}
