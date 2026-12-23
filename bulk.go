package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// BulkMode says how a bulk update applies a list to each entity.
type BulkMode string

// Bulk modes. The zero value sends none, which Cove takes as [BulkAdd]: to
// replace or empty a list, say [BulkSet].
const (
	BulkSet    BulkMode = "set"
	BulkAdd    BulkMode = "add"
	BulkRemove BulkMode = "remove"
)

// TagBulkUpdate changes many tags at once. Nil fields are left alone; a list
// applies by its mode. Clear empties fields; only [TagFieldTagGroup] can be
// cleared in bulk.
type TagBulkUpdate struct {
	Description          *string    `json:"description,omitempty"`
	Color                *string    `json:"color,omitempty"`
	TagGroupID           *int       `json:"tagGroupId,omitempty"`
	MinOccurrenceSec     *float64   `json:"minOccurrenceSec,omitempty"`
	MinOccurrencePercent *float64   `json:"minOccurrencePercent,omitempty"`
	Organized            *bool      `json:"organized,omitempty"`
	Favorite             *bool      `json:"favorite,omitempty"`
	Rating               *int       `json:"rating,omitempty"` // 0 to 100, per user
	ParentIDs            []int      `json:"parentIds,omitzero"`
	ParentMode           BulkMode   `json:"parentMode,omitempty"`
	ChildIDs             []int      `json:"childIds,omitzero"`
	ChildMode            BulkMode   `json:"childMode,omitempty"`
	Clear                []TagField `json:"clearFields,omitempty"`
}

// PerformerBulkUpdate changes many performers at once, by the rules of
// [TagBulkUpdate]. Only [PerformerFieldCountry] can be cleared in bulk;
// ClearCustomFields names custom fields to empty.
type PerformerBulkUpdate struct {
	Gender            *Gender          `json:"gender,omitempty"`
	Country           *string          `json:"country,omitempty"`
	Details           *string          `json:"details,omitempty"`
	Favorite          *bool            `json:"favorite,omitempty"`
	Rating            *int             `json:"rating,omitempty"` // 0 to 100, per user
	TagIDs            []int            `json:"tagIds,omitzero"`
	TagMode           BulkMode         `json:"tagMode,omitempty"`
	CustomFields      map[string]any   `json:"customFields,omitzero"`
	CustomFieldMode   BulkMode         `json:"customFieldMode,omitempty"`
	Clear             []PerformerField `json:"-"`
	ClearCustomFields []string         `json:"-"`
}

// StudioBulkUpdate changes many studios at once, by the rules of
// [TagBulkUpdate]. [StudioFieldParent] and [StudioFieldDetails] can be
// cleared in bulk.
type StudioBulkUpdate struct {
	Details   *string       `json:"details,omitempty"`
	Organized *bool         `json:"organized,omitempty"`
	Favorite  *bool         `json:"favorite,omitempty"`
	Rating    *int          `json:"rating,omitempty"` // 0 to 100, per user
	TagIDs    []int         `json:"tagIds,omitzero"`
	TagMode   BulkMode      `json:"tagMode,omitempty"`
	Clear     []StudioField `json:"clearFields,omitempty"`
}

// BulkUpdateTags applies u to every tag in ids and returns how many
// there were: an id that does not exist is skipped.
func (c *Client) BulkUpdateTags(ctx context.Context, ids []int, u TagBulkUpdate) (int, error) {
	if err := checkRating(u.Rating); err != nil {
		return 0, err
	}
	if err := refuseBlank("Clear", map[string]*string{"description": u.Description, "color": u.Color}); err != nil {
		return 0, err
	}
	if _, err := clearBody("tag (bulk)", []TagField{TagFieldTagGroup}, u.Clear); err != nil {
		return 0, err
	}
	return c.bulkUpdate(ctx, "tags", ids, u)
}

// BulkUpdatePerformers applies u to every performer in ids. An id that does
// not exist is skipped.
func (c *Client) BulkUpdatePerformers(ctx context.Context, ids []int, u PerformerBulkUpdate) (int, error) {
	if err := checkRating(u.Rating); err != nil {
		return 0, err
	}
	if err := refuseBlank("Clear", map[string]*string{"gender": (*string)(u.Gender), "country": u.Country, "details": u.Details}); err != nil {
		return 0, err
	}
	if err := checkPerformer(u.Gender, nil); err != nil {
		return 0, err
	}
	body, err := clearBody("performer (bulk)", []PerformerField{PerformerFieldCountry}, u.Clear)
	if err != nil {
		return 0, err
	}
	names := body["clearFields"].([]string)
	for _, k := range u.ClearCustomFields {
		names = append(names, "customFields."+k)
	}
	type plain PerformerBulkUpdate
	return c.bulkUpdate(ctx, "performers", ids, struct {
		plain
		Clear []string `json:"clearFields,omitempty"`
	}{plain(u), names})
}

// BulkUpdateStudios applies u to every studio in ids and returns how many
// there were: an id that does not exist is skipped.
func (c *Client) BulkUpdateStudios(ctx context.Context, ids []int, u StudioBulkUpdate) (int, error) {
	if err := checkRating(u.Rating); err != nil {
		return 0, err
	}
	if err := refuseBlank("Clear", map[string]*string{"details": u.Details}); err != nil {
		return 0, err
	}
	if _, err := clearBody("studio (bulk)", []StudioField{StudioFieldParent, StudioFieldDetails}, u.Clear); err != nil {
		return 0, err
	}
	return c.bulkUpdate(ctx, "studios", ids, u)
}

// VideoBulkUpdate changes many videos at once, by the rules of
// [TagBulkUpdate]. [FieldStudio], [FieldDate], [FieldCode] and
// [FieldDirector] can be cleared in bulk.
type VideoBulkUpdate struct {
	Code     *string `json:"code,omitempty"`
	Director *string `json:"director,omitempty"`
	Date     *string `json:"date,omitempty"`

	Organized       *bool              `json:"organized,omitempty"`
	IsVR            *bool              `json:"isVr,omitempty"`
	Favorite        *bool              `json:"favorite,omitempty"`
	Rating          *int               `json:"rating,omitempty"` // 0 to 100, per user
	StudioID        *int               `json:"studioId,omitempty"`
	TagIDs          []int              `json:"tagIds,omitzero"`
	TagMode         BulkMode           `json:"tagMode,omitempty"`
	PerformerIDs    []int              `json:"performerIds,omitzero"`
	PerformerMode   BulkMode           `json:"performerMode,omitempty"`
	GalleryIDs      []int              `json:"galleryIds,omitzero"`
	GalleryMode     BulkMode           `json:"galleryMode,omitempty"`
	Groups          []VideoGroupMember `json:"groupIds,omitzero"`
	GroupMode       BulkMode           `json:"groupMode,omitempty"`
	CustomFields    map[string]any     `json:"customFields,omitzero"`
	CustomFieldMode BulkMode           `json:"customFieldMode,omitempty"`

	Clear             []VideoField `json:"-"`
	ClearCustomFields []string     `json:"-"` // custom fields to empty
}

// BulkUpdateVideos applies u to every video in ids and returns how many
// there were: an id that does not exist is skipped.
func (c *Client) BulkUpdateVideos(ctx context.Context, ids []int, u VideoBulkUpdate) (int, error) {
	if err := checkRating(u.Rating); err != nil {
		return 0, err
	}
	if err := refuseBlank("Clear", map[string]*string{"code": u.Code, "director": u.Director, "date": u.Date}); err != nil {
		return 0, err
	}
	body, err := clearBody("video (bulk)", []VideoField{FieldStudio, FieldDate, FieldCode, FieldDirector}, u.Clear)
	if err != nil {
		return 0, err
	}
	names := body["clearFields"].([]string)
	for _, k := range u.ClearCustomFields {
		names = append(names, "customFields."+k)
	}
	type plain VideoBulkUpdate
	return c.bulkUpdate(ctx, "videos", ids, struct {
		plain
		Clear []string `json:"clearFields,omitempty"`
	}{plain(u), names})
}

// clearedOnly refuses a field both set and cleared: which one wins depends on
// the entity.
func clearedOnly(body map[string]json.RawMessage) error {
	var names []string
	var custom map[string]any
	if v, ok := body["clearFields"]; ok {
		if err := json.Unmarshal(v, &names); err != nil {
			return err
		}
	}
	if v, ok := body["customFields"]; ok {
		if err := json.Unmarshal(v, &custom); err != nil {
			return err
		}
	}
	for _, n := range names {
		_, set := body[n]
		if key, ok := strings.CutPrefix(n, "customFields."); ok {
			_, set = custom[key]
		}
		if set {
			return fmt.Errorf("cove: %s is both set and cleared", n)
		}
	}
	return nil
}

func (c *Client) bulkUpdate(ctx context.Context, kind string, ids []int, u any) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("cove: bulk update needs ids")
	}
	type withIDs struct {
		IDs []int `json:"ids"`
	}
	body, err := mergeJSON(withIDs{ids}, u)
	if err != nil {
		return 0, err
	}
	if err := clearedOnly(body); err != nil {
		return 0, err
	}
	var out struct {
		Updated int `json:"updated"`
	}
	err = c.do(ctx, http.MethodPost, "/api/"+kind+"/bulk", body, &out)
	return out.Updated, err
}

// DeleteTags deletes the tags in a background job and returns its id; wait
// for it with [Client.WaitJob].
func (c *Client) DeleteTags(ctx context.Context, ids []int) (string, error) {
	return c.bulkDelete(ctx, "tags", ids)
}

// DeletePerformers deletes the performers in a background job and returns
// its id; wait for it with [Client.WaitJob].
func (c *Client) DeletePerformers(ctx context.Context, ids []int) (string, error) {
	return c.bulkDelete(ctx, "performers", ids)
}

// DeleteStudios deletes the studios in a background job and returns its id;
// wait for it with [Client.WaitJob].
func (c *Client) DeleteStudios(ctx context.Context, ids []int) (string, error) {
	return c.bulkDelete(ctx, "studios", ids)
}

func (c *Client) bulkDelete(ctx context.Context, kind string, ids []int) (string, error) {
	if len(ids) == 0 {
		return "", errors.New("cove: bulk delete needs ids")
	}
	var out struct {
		JobID string `json:"jobId"`
	}
	if err := c.do(ctx, http.MethodDelete, "/api/"+kind+"/bulk", map[string]any{"ids": ids}, &out); err != nil {
		return "", err
	}
	return out.JobID, nil
}

// MergeTags merges the sources into the target tag, deleting the sources,
// and returns the target. Cove refuses with [ErrConflict] when extensions
// still refer to a source, and skips a source that does not exist.
func (c *Client) MergeTags(ctx context.Context, targetID int, sourceIDs []int) (*Tag, error) {
	var t Tag
	if err := c.merge(ctx, "tags", targetID, sourceIDs, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// MergePerformers merges the sources into the target performer, deleting the
// sources, and returns the target. A missing source is skipped.
func (c *Client) MergePerformers(ctx context.Context, targetID int, sourceIDs []int) (*Performer, error) {
	var p Performer
	if err := c.merge(ctx, "performers", targetID, sourceIDs, &p); err != nil {
		return nil, err
	}
	scrubImage(&p.ImagePath)
	return &p, nil
}

// MergeStudios merges the sources into the target studio, deleting the
// sources, and returns the target. A missing source is skipped.
func (c *Client) MergeStudios(ctx context.Context, targetID int, sourceIDs []int) (*Studio, error) {
	var s Studio
	if err := c.merge(ctx, "studios", targetID, sourceIDs, &s); err != nil {
		return nil, err
	}
	scrubImage(&s.ImagePath)
	return &s, nil
}

func (c *Client) merge(ctx context.Context, kind string, targetID int, sourceIDs []int, out any) error {
	if len(sourceIDs) == 0 {
		return errors.New("cove: merge needs sources")
	}
	body := map[string]any{"targetId": targetID, "sourceIds": sourceIDs}
	return c.do(ctx, http.MethodPost, "/api/"+kind+"/merge", body, out)
}

// AddTagAlias adds one alias on the server, keeping the tag's other aliases
// even if another client changes them at the same time.
func (c *Client) AddTagAlias(ctx context.Context, id int, alias string) (*Tag, error) {
	var t Tag
	if err := c.addAlias(ctx, "tags", id, alias, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// AddStudioAlias adds one alias on the server, as [Client.AddTagAlias].
func (c *Client) AddStudioAlias(ctx context.Context, id int, alias string) (*Studio, error) {
	var s Studio
	if err := c.addAlias(ctx, "studios", id, alias, &s); err != nil {
		return nil, err
	}
	scrubImage(&s.ImagePath)
	return &s, nil
}

func (c *Client) addAlias(ctx context.Context, kind string, id int, alias string, out any) error {
	if err := refuseBlank("an update", map[string]*string{"alias": &alias}); err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/%s/%d/aliases", kind, id), map[string]string{"alias": alias}, out)
}
