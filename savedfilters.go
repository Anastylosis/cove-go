package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// FilterMode is the list a saved filter is for. An extension's list is
// "ext:<id>:<list>".
type FilterMode string

// Filter modes.
const (
	FilterModeVideos      FilterMode = "videos"
	FilterModePerformers  FilterMode = "performers"
	FilterModeStudios     FilterMode = "studios"
	FilterModeGalleries   FilterMode = "galleries"
	FilterModeGroups      FilterMode = "groups"
	FilterModeTags        FilterMode = "tags"
	FilterModeImages      FilterMode = "images"
	FilterModeAudios      FilterMode = "audios"
	FilterModeFaces       FilterMode = "faces"
	FilterModeTexts       FilterMode = "texts"
	FilterModeSegments    FilterMode = "segments"
	FilterModeRawSegments FilterMode = "rawsegments"
	FilterModeGroupItems  FilterMode = "groupitems"
)

// SavedFilter is a filter a user saved for one list. The filters are JSON
// text, as Cove's interface writes them, re-spaced when read back; Cove
// keeps them per user.
type SavedFilter struct {
	ID           int        `json:"id"`
	Mode         FilterMode `json:"mode"`
	Name         string     `json:"name"`
	FindFilter   *string    `json:"findFilter"`
	ObjectFilter *string    `json:"objectFilter"`
	UIOptions    *string    `json:"uiOptions"`
}

// SavedFilterCreate is a new saved filter. Empty filters are not sent.
type SavedFilterCreate struct {
	Mode         FilterMode `json:"mode"`
	Name         string     `json:"name"`
	FindFilter   string     `json:"findFilter,omitempty"`
	ObjectFilter string     `json:"objectFilter,omitempty"`
	UIOptions    string     `json:"uiOptions,omitempty"`
}

// SavedFilterUpdate changes a saved filter; nil leaves a field.
type SavedFilterUpdate struct {
	Mode         *FilterMode `json:"mode,omitempty"`
	Name         *string     `json:"name,omitempty"`
	FindFilter   *string     `json:"findFilter,omitempty"`
	ObjectFilter *string     `json:"objectFilter,omitempty"`
	UIOptions    *string     `json:"uiOptions,omitempty"`
}

// SavedFilters returns the user's saved filters for mode (all modes when
// empty), by name.
func (c *Client) SavedFilters(ctx context.Context, mode FilterMode) ([]SavedFilter, error) {
	path := "/api/savedfilters"
	if mode != "" {
		path += "?" + url.Values{"mode": {string(mode)}}.Encode()
	}
	var out []SavedFilter
	return out, c.do(ctx, http.MethodGet, path, nil, &out)
}

// GetSavedFilter returns one of the user's saved filters; another user's,
// or a missing id, gives [ErrNotFound].
func (c *Client) GetSavedFilter(ctx context.Context, id int) (*SavedFilter, error) {
	return c.savedFilterCall(ctx, http.MethodGet, id, nil)
}

// CreateSavedFilter saves a filter. A name the user already has for the
// mode gives [ErrConflict].
func (c *Client) CreateSavedFilter(ctx context.Context, f SavedFilterCreate) (*SavedFilter, error) {
	if strings.TrimSpace(string(f.Mode)) == "" || strings.TrimSpace(f.Name) == "" {
		return nil, errors.New("cove: a saved filter needs a mode and a name")
	}
	var out SavedFilter
	if err := c.do(ctx, http.MethodPost, "/api/savedfilters", f, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateSavedFilter applies u and returns the filter as saved.
func (c *Client) UpdateSavedFilter(ctx context.Context, id int, u SavedFilterUpdate) (*SavedFilter, error) {
	if (u.Name != nil && strings.TrimSpace(*u.Name) == "") || (u.Mode != nil && strings.TrimSpace(string(*u.Mode)) == "") {
		return nil, errors.New("cove: a saved filter's name and mode cannot be blank")
	}
	return c.savedFilterCall(ctx, http.MethodPut, id, u)
}

// DeleteSavedFilter deletes one of the user's saved filters.
func (c *Client) DeleteSavedFilter(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/savedfilters/%d", id), nil, nil)
}

func (c *Client) savedFilterCall(ctx context.Context, method string, id int, body any) (*SavedFilter, error) {
	var out SavedFilter
	if err := c.do(ctx, method, fmt.Sprintf("/api/savedfilters/%d", id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
