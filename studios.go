package cove

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Studio is a Cove studio.
type Studio struct {
	ID           int            `json:"id"`
	Name         string         `json:"name"`
	Aliases      []string       `json:"aliases"`
	ParentID     *int           `json:"parentId"`
	ParentName   *string        `json:"parentName"`
	Details      *string        `json:"details"`
	Favorite     bool           `json:"favorite"`
	Organized    bool           `json:"organized"`
	URLs         []string       `json:"urls"`
	Tags         []Tag          `json:"tags"`
	RemoteIDs    []RemoteID     `json:"remoteIds"`
	CustomFields map[string]any `json:"customFields"`
	// ImagePath is relative to the server root, with Cove's access_token
	// parameter removed.
	ImagePath        *string   `json:"imagePath"`
	VideoCount       int       `json:"videoCount"`
	ImageCount       int       `json:"imageCount"`
	GalleryCount     int       `json:"galleryCount"`
	GroupCount       int       `json:"groupCount"`
	PerformerCount   int       `json:"performerCount"`
	ChildStudioCount int       `json:"childStudioCount"`
	AudioCount       int       `json:"audioCount"`
	TextCount        int       `json:"textCount"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	// ImportWarnings say what the last metadata-server import could not do.
	ImportWarnings []string `json:"importWarnings"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Lists leave it out.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

// StudioCreate is a new studio. Empty fields are not sent.
type StudioCreate struct {
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases,omitempty"`
	ParentID int      `json:"parentId,omitempty"`
	Details  string   `json:"details,omitempty"`
	// Favorite and Organized are always sent: Cove's create request
	// requires them.
	Favorite     bool           `json:"favorite"`
	Organized    bool           `json:"organized"`
	Rating       int            `json:"rating,omitempty"` // 1 to 100; 0 is not sent
	URLs         []string       `json:"urls,omitempty"`
	TagIDs       []int          `json:"tagIds,omitempty"`
	RemoteIDs    []RemoteID     `json:"remoteIds,omitempty"`
	CustomFields map[string]any `json:"customFields,omitempty"`
}

// StudioUpdate changes a studio, by the rules of [VideoUpdate]: nil leaves a
// field, a set list replaces it, blank strings are refused and clearing goes
// through [Client.ClearStudioFields].
type StudioUpdate struct {
	Name      *string `json:"name,omitempty"`
	ParentID  *int    `json:"parentId,omitempty"`
	Details   *string `json:"details,omitempty"`
	Favorite  *bool   `json:"favorite,omitempty"`
	Organized *bool   `json:"organized,omitempty"`
	// Rating is 0 to 100, the rating of the user behind the token or
	// login; Cove has no way to unset it here.
	Rating *int `json:"rating,omitempty"`

	URLs      []string   `json:"urls,omitzero"`
	Aliases   []string   `json:"aliases,omitzero"`
	TagIDs    []int      `json:"tagIds,omitzero"`
	RemoteIDs []RemoteID `json:"remoteIds,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// StudioField names a field [Client.ClearStudioFields] can empty.
type StudioField string

// Clearable studio fields.
const (
	StudioFieldParent  StudioField = "parentId"
	StudioFieldDetails StudioField = "details"
)

// UpdateStudio applies u and returns the studio as Cove saved it. A name
// another studio has gives [ErrConflict].
func (c *Client) UpdateStudio(ctx context.Context, id int, u StudioUpdate) (*Studio, error) {
	if err := checkRating(u.Rating); err != nil {
		return nil, err
	}
	if err := refuseBlank("ClearStudioFields", map[string]*string{"name": u.Name, "details": u.Details}); err != nil {
		return nil, err
	}
	return c.putStudio(ctx, id, u)
}

// ClearStudioFields empties the named fields in one request.
func (c *Client) ClearStudioFields(ctx context.Context, id int, fields ...StudioField) (*Studio, error) {
	body, err := clearBody("studio", []StudioField{StudioFieldParent, StudioFieldDetails}, fields)
	if err != nil {
		return nil, err
	}
	return c.putStudio(ctx, id, body)
}

func (c *Client) putStudio(ctx context.Context, id int, body any) (*Studio, error) {
	var s Studio
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/studios/%d", id), body, &s); err != nil {
		return nil, err
	}
	scrubImage(&s.ImagePath)
	return &s, nil
}
