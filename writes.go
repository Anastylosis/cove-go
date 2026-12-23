package cove

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// VideoUpdate changes a video: nil leaves a field, a set list replaces it,
// blank strings are refused. See docs/usage.md#writing-videos.
type VideoUpdate struct {
	Title          *string `json:"title,omitempty"`
	Code           *string `json:"code,omitempty"`
	Details        *string `json:"details,omitempty"`
	Director       *string `json:"director,omitempty"`
	Date           *string `json:"date,omitempty"`           // YYYY, YYYY-MM or YYYY-MM-DD
	ProductionDate *string `json:"productionDate,omitempty"` // as Date
	Captions       *string `json:"captions,omitempty"`
	// Rating is 0 to 100, the rating of the user behind the token or login.
	// Cove has no way to unset it here, and does not return it with the
	// video.
	Rating    *int  `json:"rating,omitempty"`
	Organized *bool `json:"organized,omitempty"`
	StudioID  *int  `json:"studioId,omitempty"`
	IsVR      *bool `json:"isVr,omitempty"`
	// VR sets an explicit layout; [FieldVR] goes back to detection.
	VR *VideoVR `json:"vr,omitempty"`
	// ClipStartSec and ClipEndSec move a sub-video within its parent; Cove
	// refuses them on any other video.
	ClipStartSec *float64 `json:"clipStartSec,omitempty"`
	ClipEndSec   *float64 `json:"clipEndSec,omitempty"`

	URLs         []string `json:"urls,omitzero"`
	TagIDs       []int    `json:"tagIds,omitzero"`
	PerformerIDs []int    `json:"performerIds,omitzero"`
	GalleryIDs   []int    `json:"galleryIds,omitzero"`
	// Groups replaces the memberships. Any change makes them all anew, without
	// the titles and notes their items had: [Client.AddGroupItem] and
	// [Client.DeleteGroupItem] leave the others alone.
	Groups    []VideoGroupMember `json:"groups,omitzero"`
	RemoteIDs []RemoteID         `json:"remoteIds,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// VRProjection is how a VR video is wrapped around the viewer.
type VRProjection string

// VR projections.
const (
	VREquirectangular VRProjection = "equirectangular"
	VRFisheye         VRProjection = "fisheye"
	VRMKX200          VRProjection = "mkx200"
	VRFlat            VRProjection = "flat"
)

// VRStereoMode is where each eye's picture is.
type VRStereoMode string

// VR stereo modes.
const (
	VRMono       VRStereoMode = "mono"
	VRSideBySide VRStereoMode = "sideBySide"
	VRTopBottom  VRStereoMode = "topBottom"
)

// VideoVR is an explicit VR layout.
type VideoVR struct {
	Projection  VRProjection `json:"projection"`
	FieldOfView int          `json:"fieldOfView"`
	StereoMode  VRStereoMode `json:"stereoMode"`
	// Inferred, when read, says Cove guessed the layout; Cove ignores it in an update.
	Inferred bool `json:"inferred,omitempty"`
}

// VideoGroupMember places an item in a group. Index (0-based) works for videos
// only: Cove puts an image, audio or text first, and drops its notes there.
type VideoGroupMember struct {
	GroupID int `json:"groupId"`
	Index   int `json:"videoIndex"`
}

// VideoField names a field [Client.ClearVideoFields] can empty.
type VideoField string

// Clearable video fields.
const (
	FieldTitle    VideoField = "title"
	FieldCode     VideoField = "code"
	FieldDetails  VideoField = "details"
	FieldDirector VideoField = "director"
	FieldDate     VideoField = "date"
	FieldStudio   VideoField = "studioId"

	FieldProductionDate VideoField = "productionDate"
	FieldCaptions       VideoField = "captions"
	FieldVR             VideoField = "vr"
)

// UpdateVideo applies u and returns the video as Cove saved it. The returned
// video is fresh: it does not go through Cove's read cache.
func (c *Client) UpdateVideo(ctx context.Context, id int, u VideoUpdate) (*Video, error) {
	if err := checkRating(u.Rating); err != nil {
		return nil, err
	}
	for name, v := range map[string]*string{"title": u.Title, "code": u.Code, "details": u.Details, "director": u.Director, "date": u.Date, "productionDate": u.ProductionDate, "captions": u.Captions} {
		if v != nil && strings.TrimSpace(*v) == "" {
			return nil, fmt.Errorf("cove: blank %s would clear it; use ClearVideoFields", name)
		}
	}
	return c.putVideo(ctx, id, u)
}

// ClearVideoFields empties the named fields in one request.
func (c *Client) ClearVideoFields(ctx context.Context, id int, fields ...VideoField) (*Video, error) {
	// Strings clear by being blank; studio and VR only through clearFields,
	// which ignores the strings. Dates accept both; clearFields says what is
	// meant.
	body := map[string]any{}
	var cleared []string
	empty := ""
	for _, f := range fields {
		switch f {
		case FieldTitle, FieldCode, FieldDetails, FieldDirector, FieldCaptions:
			body[string(f)] = &empty
		case FieldDate, FieldProductionDate, FieldStudio, FieldVR:
			cleared = append(cleared, string(f))
		default:
			return nil, fmt.Errorf("cove: cannot clear video field %q", f)
		}
	}
	if len(cleared) > 0 {
		body["clearFields"] = cleared
	}
	return c.putVideo(ctx, id, body)
}

func (c *Client) putVideo(ctx context.Context, id int, body any) (*Video, error) {
	var v Video
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/videos/%d", id), body, &v); err != nil {
		return nil, err
	}
	v.scrub()
	return &v, nil
}

type bulkVideoUpdate struct {
	IDs           []int  `json:"ids"`
	TagIDs        []int  `json:"tagIds,omitempty"`
	TagMode       string `json:"tagMode,omitempty"`
	PerformerIDs  []int  `json:"performerIds,omitempty"`
	PerformerMode string `json:"performerMode,omitempty"`
}

func (c *Client) bulkVideo(ctx context.Context, id int, b bulkVideoUpdate) error {
	b.IDs = []int{id}
	var out struct {
		Updated int `json:"updated"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/videos/bulk", b, &out); err != nil {
		return err
	}
	if out.Updated == 0 {
		return fmt.Errorf("cove: video %d: %w", id, ErrNotFound)
	}
	return nil
}

// AddVideoTags adds tags to a video, keeping the ones it has. The merge
// happens on the server, so another add or remove at the same time is kept;
// a concurrent full update that sets the tag list still replaces it.
func (c *Client) AddVideoTags(ctx context.Context, id int, tagIDs ...int) error {
	if len(tagIDs) == 0 {
		return nil
	}
	return c.bulkVideo(ctx, id, bulkVideoUpdate{TagIDs: tagIDs, TagMode: "add"})
}

// RemoveVideoTags removes tags from a video; absent ones are ignored.
func (c *Client) RemoveVideoTags(ctx context.Context, id int, tagIDs ...int) error {
	if len(tagIDs) == 0 {
		return nil
	}
	return c.bulkVideo(ctx, id, bulkVideoUpdate{TagIDs: tagIDs, TagMode: "remove"})
}

// AddVideoPerformers adds performers to a video, keeping the ones it has.
func (c *Client) AddVideoPerformers(ctx context.Context, id int, performerIDs ...int) error {
	if len(performerIDs) == 0 {
		return nil
	}
	return c.bulkVideo(ctx, id, bulkVideoUpdate{PerformerIDs: performerIDs, PerformerMode: "add"})
}

// RemoveVideoPerformers removes performers from a video.
func (c *Client) RemoveVideoPerformers(ctx context.Context, id int, performerIDs ...int) error {
	if len(performerIDs) == 0 {
		return nil
	}
	return c.bulkVideo(ctx, id, bulkVideoUpdate{PerformerIDs: performerIDs, PerformerMode: "remove"})
}

// AddVideoURLs adds URLs to a video, keeping the ones it has. Cove has no add
// operation for URLs: this reads the list and writes it back whole, so a URL
// another client adds in between is lost.
func (c *Client) AddVideoURLs(ctx context.Context, id int, urls ...string) error {
	return c.editURLs(ctx, id, func(cur []string) []string {
		for _, u := range urls {
			if !slices.Contains(cur, u) {
				cur = append(cur, u)
			}
		}
		return cur
	})
}

// RemoveVideoURLs removes URLs from a video, with the same caveat as
// [Client.AddVideoURLs].
func (c *Client) RemoveVideoURLs(ctx context.Context, id int, urls ...string) error {
	return c.editURLs(ctx, id, func(cur []string) []string {
		return slices.DeleteFunc(cur, func(u string) bool { return slices.Contains(urls, u) })
	})
}

func (c *Client) editURLs(ctx context.Context, id int, edit func([]string) []string) error {
	v, err := c.GetVideo(ctx, id)
	if err != nil {
		return err
	}
	after := edit(slices.Clone(v.URLs))
	if after == nil {
		after = []string{}
	}
	if slices.Equal(v.URLs, after) {
		return nil
	}
	_, err = c.putVideo(ctx, id, map[string]any{"urls": after})
	return err
}

// CreateTag creates a tag. A name or alias already taken by any tag, in any
// case, gives [ErrConflict].
func (c *Client) CreateTag(ctx context.Context, t TagCreate) (*Tag, error) {
	var out Tag
	if err := c.do(ctx, http.MethodPost, "/api/tags", t, &out); err != nil {
		return nil, fmt.Errorf("cove: create tag %q: %w", t.Name, err)
	}
	return &out, nil
}

// CreatePerformer creates a performer. A name and disambiguation already
// taken, in any case, gives [ErrConflict].
func (c *Client) CreatePerformer(ctx context.Context, p PerformerCreate) (*Performer, error) {
	if err := checkRating(&p.Rating); err != nil {
		return nil, err
	}
	var g *Gender
	var ci *Circumcised
	if p.Gender != "" {
		g = &p.Gender
	}
	if p.Circumcised != "" {
		ci = &p.Circumcised
	}
	if err := checkPerformer(g, ci); err != nil {
		return nil, err
	}
	var out Performer
	if err := c.do(ctx, http.MethodPost, "/api/performers", p, &out); err != nil {
		return nil, fmt.Errorf("cove: create performer %q: %w", p.Name, err)
	}
	scrubImage(&out.ImagePath)
	return &out, nil
}

// CreateStudio creates a studio. A name already taken, in any case, gives
// [ErrConflict].
func (c *Client) CreateStudio(ctx context.Context, s StudioCreate) (*Studio, error) {
	if err := checkRating(&s.Rating); err != nil {
		return nil, err
	}
	var out Studio
	if err := c.do(ctx, http.MethodPost, "/api/studios", s, &out); err != nil {
		return nil, fmt.Errorf("cove: create studio %q: %w", s.Name, err)
	}
	scrubImage(&out.ImagePath)
	return &out, nil
}

// DeleteTag deletes a tag; a missing id gives [ErrNotFound].
func (c *Client) DeleteTag(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/tags/%d", id), nil, nil)
}

// DeletePerformer deletes a performer; a missing id gives [ErrNotFound].
func (c *Client) DeletePerformer(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/performers/%d", id), nil, nil)
}

// DeleteStudio deletes a studio; a missing id gives [ErrNotFound].
func (c *Client) DeleteStudio(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/studios/%d", id), nil, nil)
}
