package cove

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Bookmark says whether the user bookmarked an entity, and since when.
type Bookmark struct {
	HostType  Kind       `json:"hostType"`
	HostID    int        `json:"hostId"`
	Saved     bool       `json:"saved"`
	CreatedAt *time.Time `json:"createdAt"`
}

// Bookmarks returns everything the user bookmarked, newest first, without
// what they may not see.
func (c *Client) Bookmarks(ctx context.Context) ([]Bookmark, error) {
	var out []Bookmark
	if err := c.do(ctx, http.MethodGet, "/api/me/bookmarks", nil, &out); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Saved = true // the list leaves it out
	}
	return out, nil
}

// BookmarkStates says for many entities of one kind whether the user
// bookmarked them, once per id. A missing one counts as not bookmarked.
func (c *Client) BookmarkStates(ctx context.Context, kind Kind, ids ...int) ([]Bookmark, error) {
	if len(ids) == 0 {
		return nil, errors.New("cove: bookmark states need ids")
	}
	var out []Bookmark
	return out, c.do(ctx, http.MethodPost, "/api/me/bookmarks/batch", map[string]any{"hostType": kind, "hostIds": ids}, &out)
}

// SetBookmark adds or removes the user's bookmark of an entity. Adding one
// that is there keeps its date.
func (c *Client) SetBookmark(ctx context.Context, kind Kind, id int, saved bool) (*Bookmark, error) {
	return itemCall[Bookmark](ctx, c, http.MethodPost, "/api/me/bookmarks", map[string]any{"hostType": kind, "hostId": id, "saved": saved})
}
