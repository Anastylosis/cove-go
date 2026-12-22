package cove

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Tag is a Cove tag. Tag names and aliases share one namespace. A tag from
// a list or embedded elsewhere carries fewer fields than one from
// [Client.GetTag]: no parents, children, counts, remote ids or times.
type Tag struct {
	ID                   int            `json:"id"`
	Name                 string         `json:"name"`
	SortName             *string        `json:"sortName"`
	Description          *string        `json:"description"`
	Aliases              []string       `json:"aliases"`
	Favorite             bool           `json:"favorite"`
	Organized            bool           `json:"organized"`
	Color                *string        `json:"color"`
	TagGroupID           *int           `json:"tagGroupId"`
	TagGroupName         *string        `json:"tagGroupName"`
	TagGroupColor        *string        `json:"tagGroupColor"`
	ShowAsSegment        *bool          `json:"showAsSegment"`
	SegmentColorOverride *string        `json:"segmentColorOverride"`
	SegmentLaneOverride  *int           `json:"segmentLaneOverride"`
	MinOccurrenceSec     *float64       `json:"minOccurrenceSec"`
	MinOccurrencePercent *float64       `json:"minOccurrencePercent"`
	CustomFields         map[string]any `json:"customFields"`
	// HasImage is not known on a tag from [Client.GetTag]. ImagePath, only on
	// a tag from a list, is relative to the server root.
	HasImage  bool    `json:"hasImage"`
	ImagePath *string `json:"imagePath"`
	// On an entity: IsDerived marks a tag that comes from tag applications
	// rather than from an update. Written back in TagIDs it becomes a manual
	// one, and only when CanRemove is it one an update can take off.
	IsDerived bool  `json:"isDerived"`
	CanRemove *bool `json:"canRemove"`

	Parents        []Tag      `json:"parents"`
	Children       []Tag      `json:"children"`
	RemoteIDs      []RemoteID `json:"remoteIds"`
	VideoCount     int        `json:"videoCount"`
	PerformerCount int        `json:"performerCount"`
	StudioCount    int        `json:"studioCount"`
	ImageCount     int        `json:"imageCount"`
	GalleryCount   int        `json:"galleryCount"`
	GroupCount     int        `json:"groupCount"`
	AudioCount     int        `json:"audioCount"`
	TextCount      int        `json:"textCount"`
	SegmentCount   int        `json:"segmentCount"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	ImportWarnings []string   `json:"importWarnings"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Only a single read has it.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

// UnmarshalJSON takes Cove's token out of the image path.
func (t *Tag) UnmarshalJSON(b []byte) error {
	type plain Tag
	if err := json.Unmarshal(b, (*plain)(t)); err != nil {
		return err
	}
	scrubImage(&t.ImagePath)
	t.HasImage = t.HasImage || t.ImagePath != nil
	return nil
}

// TagCreate is a new tag. Empty fields are not sent.
type TagCreate struct {
	Name        string   `json:"name"`
	SortName    string   `json:"sortName,omitempty"`
	Description string   `json:"description,omitempty"`
	Aliases     []string `json:"aliases,omitempty"`
	ParentIDs   []int    `json:"parentIds,omitempty"`
	ChildIDs    []int    `json:"childIds,omitempty"`
	// Favorite is always sent: Cove's create request requires it.
	Favorite             bool           `json:"favorite"`
	Organized            bool           `json:"organized,omitempty"`
	Color                string         `json:"color,omitempty"`
	TagGroupID           int            `json:"tagGroupId,omitempty"`
	ShowAsSegment        *bool          `json:"showAsSegment,omitempty"`
	SegmentColorOverride string         `json:"segmentColorOverride,omitempty"`
	SegmentLaneOverride  *int           `json:"segmentLaneOverride,omitempty"`
	MinOccurrenceSec     float64        `json:"minOccurrenceSec,omitempty"`
	MinOccurrencePercent float64        `json:"minOccurrencePercent,omitempty"`
	RemoteIDs            []RemoteID     `json:"remoteIds,omitempty"`
	CustomFields         map[string]any `json:"customFields,omitempty"`
}

// TagUpdate changes a tag, by the rules of [VideoUpdate]: nil leaves a
// field, a set list replaces it, blank strings are refused and clearing goes
// through [Client.ClearTagFields].
type TagUpdate struct {
	Name                 *string  `json:"name,omitempty"`
	SortName             *string  `json:"sortName,omitempty"`
	Description          *string  `json:"description,omitempty"`
	Favorite             *bool    `json:"favorite,omitempty"`
	Organized            *bool    `json:"organized,omitempty"`
	Color                *string  `json:"color,omitempty"`
	TagGroupID           *int     `json:"tagGroupId,omitempty"`
	ShowAsSegment        *bool    `json:"showAsSegment,omitempty"`
	SegmentColorOverride *string  `json:"segmentColorOverride,omitempty"`
	SegmentLaneOverride  *int     `json:"segmentLaneOverride,omitempty"`
	MinOccurrenceSec     *float64 `json:"minOccurrenceSec,omitempty"`
	MinOccurrencePercent *float64 `json:"minOccurrencePercent,omitempty"`

	Aliases   []string   `json:"aliases,omitzero"`
	ParentIDs []int      `json:"parentIds,omitzero"`
	ChildIDs  []int      `json:"childIds,omitzero"`
	RemoteIDs []RemoteID `json:"remoteIds,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// TagField names a field [Client.ClearTagFields] can empty.
type TagField string

// Clearable tag fields.
const (
	TagFieldSortName             TagField = "sortName"
	TagFieldDescription          TagField = "description"
	TagFieldColor                TagField = "color"
	TagFieldTagGroup             TagField = "tagGroupId"
	TagFieldMinOccurrenceSec     TagField = "minOccurrenceSec"
	TagFieldMinOccurrencePercent TagField = "minOccurrencePercent"
	TagFieldShowAsSegment        TagField = "showAsSegment"
	TagFieldSegmentColorOverride TagField = "segmentColorOverride"
	TagFieldSegmentLaneOverride  TagField = "segmentLaneOverride"
)

var tagClearable = []TagField{TagFieldSortName, TagFieldDescription, TagFieldColor, TagFieldTagGroup,
	TagFieldMinOccurrenceSec, TagFieldMinOccurrencePercent, TagFieldShowAsSegment,
	TagFieldSegmentColorOverride, TagFieldSegmentLaneOverride}

// UpdateTag applies u and returns the tag as Cove saved it. A name or alias
// another tag has gives [ErrConflict].
func (c *Client) UpdateTag(ctx context.Context, id int, u TagUpdate) (*Tag, error) {
	if err := refuseBlank("ClearTagFields", map[string]*string{"name": u.Name, "sortName": u.SortName,
		"description": u.Description, "color": u.Color, "segmentColorOverride": u.SegmentColorOverride}); err != nil {
		return nil, err
	}
	return c.putTag(ctx, id, u)
}

// ClearTagFields empties the named fields in one request.
func (c *Client) ClearTagFields(ctx context.Context, id int, fields ...TagField) (*Tag, error) {
	body, err := clearBody("tag", tagClearable, fields)
	if err != nil {
		return nil, err
	}
	return c.putTag(ctx, id, body)
}

func (c *Client) putTag(ctx context.Context, id int, body any) (*Tag, error) {
	var t Tag
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/tags/%d", id), body, &t); err != nil {
		return nil, err
	}
	return &t, nil
}
