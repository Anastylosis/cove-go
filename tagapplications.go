package cove

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// TagApplication is a tag put on an entity, with where it came from: a
// person ("user"), a tagger, or a model with its confidence. A video's tags
// are the applications on it; segments and timed ranges can carry their own.
type TagApplication struct {
	ID               int       `json:"id"`
	HostType         string    `json:"hostType"`
	HostID           int       `json:"hostId"`
	ContextType      *string   `json:"contextType"`
	ContextID        *int      `json:"contextId"`
	Tag              Tag       `json:"tag"`
	SourceKey        string    `json:"sourceKey"`
	SourceRunID      *string   `json:"sourceRunId"`
	ModelKey         *string   `json:"modelKey"`
	Confidence       *float64  `json:"confidence"`
	TotalDurationSec *float64  `json:"totalDurationSec"`
	HostDurationSec  *float64  `json:"hostDurationSec"`
	AppliedAt        time.Time `json:"appliedAt"`
}

// TagApplicationCreate puts a tag on an entity. An empty SourceKey is
// Cove's "user".
type TagApplicationCreate struct {
	HostType         Kind     `json:"hostType"`
	HostID           int      `json:"hostId"`
	TagID            int      `json:"tagId"`
	SourceKey        string   `json:"sourceKey,omitempty"`
	ContextType      string   `json:"contextType,omitempty"`
	ContextID        int      `json:"contextId,omitempty"`
	SourceRunID      string   `json:"sourceRunId,omitempty"`
	ModelKey         string   `json:"modelKey,omitempty"`
	Confidence       *float64 `json:"confidence,omitempty"`
	TotalDurationSec *float64 `json:"totalDurationSec,omitempty"`
	HostDurationSec  *float64 `json:"hostDurationSec,omitempty"`
}

// TagApplicationFilter narrows [Client.TagApplications]; zero fields do not
// filter.
type TagApplicationFilter struct {
	HostType    Kind
	HostID      int
	ContextType string
	ContextID   int
}

// TagApplications returns the tag applications matching f, grouped by
// context and tag group.
func (c *Client) TagApplications(ctx context.Context, f TagApplicationFilter) ([]TagApplication, error) {
	v := url.Values{}
	if f.HostType != "" {
		v.Set("hostType", string(f.HostType))
	}
	if f.HostID > 0 {
		v.Set("hostId", strconv.Itoa(f.HostID))
	}
	if f.ContextType != "" {
		v.Set("contextType", f.ContextType)
	}
	if f.ContextID > 0 {
		v.Set("contextId", strconv.Itoa(f.ContextID))
	}
	var out []TagApplication
	return out, c.do(ctx, http.MethodGet, withQuery("/api/tagapplications", v), nil, &out)
}

// CreateTagApplication puts a tag on an entity and returns the application.
func (c *Client) CreateTagApplication(ctx context.Context, a TagApplicationCreate) (*TagApplication, error) {
	var out TagApplication
	if err := c.do(ctx, http.MethodPost, "/api/tagapplications", a, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteTagApplication removes one application.
func (c *Client) DeleteTagApplication(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/tagapplications/%d", id), nil, nil)
}

// RemoveTagFromEntity removes the applications of the tag on the entity as a
// whole, whatever their source. It does not take off a tag set by an update, for
// which there are the updates and [Client.RemoveVideoTags], nor an application
// on a segment, face or performer of it. Nothing to remove gives
// [ErrNotFound].
func (c *Client) RemoveTagFromEntity(ctx context.Context, kind Kind, hostID, tagID int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/tagapplications/host/%s/%d/tag/%d", kind, hostID, tagID), nil, nil)
}

// FieldProvenance says where a field's value came from.
type FieldProvenance struct {
	Field       string          `json:"fieldKey"`
	SourceKey   string          `json:"sourceKey"`
	SourceRunID *string         `json:"sourceRunId"`
	ModelKey    *string         `json:"modelKey"`
	Value       json.RawMessage `json:"value"`
	Confidence  *float64        `json:"confidence"`
	CreatedAt   time.Time       `json:"createdAt"`
}
