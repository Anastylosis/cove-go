package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// GroupItemKind is what a group item holds.
type GroupItemKind string

// Group item kinds. GroupItemVideoRange is part of a video, from StartSec to
// EndSec.
const (
	GroupItemVideo      GroupItemKind = "video"
	GroupItemVideoRange GroupItemKind = "videoRange"
	GroupItemImage      GroupItemKind = "image"
	GroupItemAudio      GroupItemKind = "audio"
	GroupItemText       GroupItemKind = "text"
	GroupItemGroup      GroupItemKind = "group"
	GroupItemPerformer  GroupItemKind = "performer"
	GroupItemStudio     GroupItemKind = "studio"
	GroupItemTag        GroupItemKind = "tag"
	GroupItemGallery    GroupItemKind = "gallery"
	GroupItemFace       GroupItemKind = "face"
	GroupItemSegment    GroupItemKind = "segment"
)

// GroupItem is one entry of a static group, or of what a dynamic group's
// query resolves to.
type GroupItem struct {
	ID         int           `json:"id"`
	GroupID    int           `json:"groupId"`
	OrderIndex int           `json:"orderIndex"`
	Kind       GroupItemKind `json:"kind"`
	HostType   Kind          `json:"hostType"`
	HostID     int           `json:"hostId"`
	// The names of the held video, image or group, by kind.
	VideoID        *int     `json:"videoId"`
	VideoTitle     *string  `json:"videoTitle"`
	ImageID        *int     `json:"imageId"`
	ImageTitle     *string  `json:"imageTitle"`
	ChildGroupID   *int     `json:"childGroupId"`
	ChildGroupName *string  `json:"childGroupName"`
	StartSec       *float64 `json:"startSec"`
	EndSec         *float64 `json:"endSec"`
	Title          *string  `json:"title"`
	Notes          *string  `json:"notes"`
	// Where an item made from a segment span came from.
	SourceSpanKey   *string    `json:"sourceSpanKey"`
	SourceProfileID *int       `json:"sourceProfileId"`
	SourceQueryJSON *string    `json:"sourceQueryJson"`
	SnapshotAt      *time.Time `json:"snapshotAt"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// GroupItems returns every item of the group, in order.
func (c *Client) GroupItems(ctx context.Context, groupID int) ([]GroupItem, error) {
	var out []GroupItem
	return out, c.do(ctx, http.MethodGet, fmt.Sprintf("/api/groups/%d/items", groupID), nil, &out)
}

// GroupItemQuery sorts and searches a page of group items. The zero value
// lists them in the group's order.
type GroupItemQuery struct {
	Sort  string // order (the default), title, kind or created_at
	Desc  bool
	Query string // words in the title
}

// FindGroupItems returns one page of the group's items (1-based, at most
// [MaxPerPage]) plus the total count.
func (c *Client) FindGroupItems(ctx context.Context, groupID int, q GroupItemQuery, pageNum, perPage int) ([]GroupItem, int, error) {
	if pageNum < 1 {
		pageNum = 1
	}
	if perPage < 1 || perPage > MaxPerPage {
		perPage = MaxPerPage
	}
	v := url.Values{"page": {strconv.Itoa(pageNum)}, "perPage": {strconv.Itoa(perPage)}}
	if q.Sort != "" {
		v.Set("sort", q.Sort)
	}
	if q.Desc {
		v.Set("direction", "desc")
	}
	if q.Query != "" {
		v.Set("q", q.Query)
	}
	var p page[GroupItem]
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/groups/%d/items/page?%s", groupID, v.Encode()), nil, &p); err != nil {
		return nil, 0, err
	}
	return p.Items, p.TotalCount, nil
}

// GroupItemCreate is a new item for a static group. HostID is the id of the
// entity of the kind; the title defaults to the entity's.
type GroupItemCreate struct {
	Kind   GroupItemKind `json:"kind"`
	HostID int           `json:"hostId"`
	// Position is the place among the group's items and sub-groups; nil
	// appends.
	Position *int `json:"-"`
	// StartSec and EndSec bound a [GroupItemVideoRange], which needs both.
	StartSec        *float64 `json:"startSec,omitempty"`
	EndSec          *float64 `json:"endSec,omitempty"`
	Title           string   `json:"title,omitempty"`
	Notes           string   `json:"notes,omitempty"`
	SourceSpanKey   string   `json:"sourceSpanKey,omitempty"`
	SourceProfileID int      `json:"sourceProfileId,omitempty"`
	SourceQueryJSON string   `json:"sourceQueryJson,omitempty"`
}

// AddGroupItem adds an item to a static group and returns it. A dynamic
// group answers 400: snapshot it first ([Client.SnapshotGroup]).
func (c *Client) AddGroupItem(ctx context.Context, groupID int, it GroupItemCreate) (*GroupItem, error) {
	if it.Kind == "" || it.HostID <= 0 {
		return nil, errors.New("cove: a group item needs a kind and a host id")
	}
	if it.Kind == GroupItemVideoRange && (it.StartSec == nil || it.EndSec == nil) {
		return nil, errors.New("cove: a video range needs a start and an end")
	}
	pos := appendIndex
	if it.Position != nil {
		pos = *it.Position
	}
	body, err := mergeJSON(it, map[string]int{"orderIndex": pos})
	if err != nil {
		return nil, err
	}
	var out GroupItem
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/groups/%d/items", groupID), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GroupItemUpdate changes an item: nil leaves a field. Blank strings are
// refused; clearing goes through [Client.ClearGroupItemFields].
type GroupItemUpdate struct {
	Position *int
	Kind     *GroupItemKind
	StartSec *float64
	EndSec   *float64
	Title    *string
	Notes    *string
}

// GroupItemField names a field [Client.ClearGroupItemFields] can empty.
type GroupItemField string

// Clearable group item fields.
const (
	GroupItemFieldTitle GroupItemField = "title"
	GroupItemFieldNotes GroupItemField = "notes"
)

type groupItemPut struct {
	OrderIndex int           `json:"orderIndex"`
	Kind       GroupItemKind `json:"kind"`
	StartSec   *float64      `json:"startSec"`
	EndSec     *float64      `json:"endSec"`
	Title      *string       `json:"title"`
	Notes      *string       `json:"notes"`
}

// UpdateGroupItem applies u and returns the item as saved. Cove replaces an
// item whole, so the client reads it first.
func (c *Client) UpdateGroupItem(ctx context.Context, groupID, id int, u GroupItemUpdate) (*GroupItem, error) {
	if err := refuseBlank("ClearGroupItemFields", map[string]*string{"title": u.Title, "notes": u.Notes}); err != nil {
		return nil, err
	}
	return c.putGroupItem(ctx, groupID, id, func(p *groupItemPut) {
		if u.Position != nil {
			p.OrderIndex = *u.Position
		}
		if u.Kind != nil {
			p.Kind = *u.Kind
		}
		if u.StartSec != nil {
			p.StartSec = u.StartSec
		}
		if u.EndSec != nil {
			p.EndSec = u.EndSec
		}
		if u.Title != nil {
			p.Title = u.Title
		}
		if u.Notes != nil {
			p.Notes = u.Notes
		}
	})
}

// ClearGroupItemFields empties the named fields.
func (c *Client) ClearGroupItemFields(ctx context.Context, groupID, id int, fields ...GroupItemField) (*GroupItem, error) {
	if _, err := clearBody("group item", []GroupItemField{GroupItemFieldTitle, GroupItemFieldNotes}, fields); err != nil {
		return nil, err
	}
	return c.putGroupItem(ctx, groupID, id, func(p *groupItemPut) {
		for _, f := range fields {
			switch f {
			case GroupItemFieldTitle:
				p.Title = nil
			case GroupItemFieldNotes:
				p.Notes = nil
			}
		}
	})
}

func (c *Client) putGroupItem(ctx context.Context, groupID, id int, edit func(*groupItemPut)) (*GroupItem, error) {
	items, err := c.GroupItems(ctx, groupID)
	if err != nil {
		return nil, err
	}
	var p *groupItemPut
	for _, it := range items {
		if it.ID == id {
			p = &groupItemPut{OrderIndex: it.OrderIndex, Kind: it.Kind, StartSec: it.StartSec, EndSec: it.EndSec, Title: it.Title, Notes: it.Notes}
		}
	}
	if p == nil {
		return nil, fmt.Errorf("cove: group %d item %d: %w", groupID, id, ErrNotFound)
	}
	stored := p.OrderIndex
	edit(p)
	if p.OrderIndex == stored {
		// Cove reads the position as a rank among everything in the group, but
		// the stored numbers can repeat or skip: send the item's rank.
		if p.OrderIndex, err = c.groupItemRank(ctx, groupID, id, stored, items); err != nil {
			return nil, err
		}
	}
	var out GroupItem
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/groups/%d/items/%d", groupID, id), p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) groupItemRank(ctx context.Context, groupID, id, stored int, items []GroupItem) (int, error) {
	rank := slices.IndexFunc(items, func(it GroupItem) bool { return it.ID == id })
	subs, err := c.SubGroups(ctx, groupID)
	if err != nil {
		return 0, err
	}
	for _, s := range subs {
		if s.OrderIndexInParent != nil && *s.OrderIndexInParent < stored { // an item comes first on a tie
			rank++
		}
	}
	return rank, nil
}

// DeleteGroupItem removes an item from a static group.
func (c *Client) DeleteGroupItem(ctx context.Context, groupID, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/groups/%d/items/%d", groupID, id), nil, nil)
}

// RemoveGroupHosts removes every item of this kind holding one of hostIDs,
// and returns how many went.
func (c *Client) RemoveGroupHosts(ctx context.Context, groupID int, kind GroupItemKind, hostIDs ...int) (int, error) {
	if kind == "" || len(hostIDs) == 0 {
		return 0, errors.New("cove: removing hosts needs a kind and ids")
	}
	var out struct {
		Removed int `json:"removed"`
	}
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/groups/%d/items/remove-hosts", groupID),
		map[string]any{"kind": kind, "hostIds": hostIDs}, &out)
	return out.Removed, err
}

// ReorderGroupItems puts the listed items in this order after the first start
// of those not listed.
func (c *Client) ReorderGroupItems(ctx context.Context, groupID, start int, ids ...int) error {
	if len(ids) == 0 {
		return errors.New("cove: reordering needs items")
	}
	return c.do(ctx, http.MethodPut, fmt.Sprintf("/api/groups/%d/items/reorder", groupID), map[string]any{"ids": ids, "startIndex": start}, nil)
}

// GroupContent names an item (SubGroup false) or a sub-group of a group.
type GroupContent struct {
	ID       int
	SubGroup bool
}

// ReorderGroupContents puts the listed items and sub-groups in this order,
// in the places they hold now; what is not listed stays.
func (c *Client) ReorderGroupContents(ctx context.Context, groupID int, entries ...GroupContent) error {
	if len(entries) == 0 {
		return errors.New("cove: reordering needs items or sub-groups")
	}
	type ref struct {
		Kind string `json:"kind"`
		ID   int    `json:"id"`
	}
	refs := make([]ref, len(entries))
	for i, e := range entries {
		refs[i] = ref{"item", e.ID}
		if e.SubGroup {
			refs[i].Kind = "group"
		}
	}
	return c.do(ctx, http.MethodPut, fmt.Sprintf("/api/groups/%d/contents/reorder", groupID), map[string]any{"entries": refs}, nil)
}

// GroupSpan is a part of the video VideoID to add as a [GroupItemVideoRange]:
// from StartSec to EndSec (the whole video without them), or a segment span by
// its SpanKey and the display ProfileID it comes from.
type GroupSpan struct {
	SpanKey   string   `json:"spanKey,omitempty"`
	VideoID   int      `json:"videoId,omitempty"`
	StartSec  *float64 `json:"startSec,omitempty"`
	EndSec    *float64 `json:"endSec,omitempty"`
	Title     string   `json:"title,omitempty"`
	ProfileID int      `json:"profileId,omitempty"`
	// DerivedQuery is the query the span comes from, when it is not a
	// profile's.
	DerivedQuery *SpanQuery `json:"derivedQuery,omitempty"`
}

// AddGroupSpans adds video ranges to a static group and returns the items.
func (c *Client) AddGroupSpans(ctx context.Context, groupID int, spans ...GroupSpan) ([]GroupItem, error) {
	if len(spans) == 0 {
		return nil, errors.New("cove: adding spans needs spans")
	}
	for _, s := range spans {
		if s.VideoID == 0 {
			return nil, errors.New("cove: a span needs its video")
		}
	}
	var out []GroupItem
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/groups/%d/items/from-spans", groupID), map[string]any{"spans": spans}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// PlaybackItem is one entry of a group's playback manifest.
type PlaybackItem struct {
	GroupItemID int  `json:"groupItemId"`
	HostType    Kind `json:"hostType"`
	HostID      int  `json:"hostId"`
	// The held media, by kind.
	VideoID    *int    `json:"videoId"`
	AudioID    *int    `json:"audioId"`
	ImageID    *int    `json:"imageId"`
	TextID     *int    `json:"textId"`
	SegmentID  *int    `json:"segmentId"`
	VideoTitle *string `json:"videoTitle"`
	// Src and PosterPath are relative to the server root.
	Src                string   `json:"src"`
	StartSec           float64  `json:"startSec"`
	EndSec             *float64 `json:"endSec"`
	DurationSec        *float64 `json:"durationSec"`
	DisplayDurationSec *float64 `json:"displayDurationSec"`
	PosterPath         *string  `json:"posterPath"`
	Title              *string  `json:"title"`
	Format             *string  `json:"format"`
	HasVideoTrack      bool     `json:"hasVideoTrack"`
	// The sub-group an entry comes from, when it does.
	SourceGroupID    *int    `json:"sourceGroupId"`
	SourceGroupName  *string `json:"sourceGroupName"`
	SourceTopGroupID *int    `json:"sourceTopGroupId"`
}

// GroupPlaybackManifest returns what a player plays for the group, sub-groups
// expanded, in order.
func (c *Client) GroupPlaybackManifest(ctx context.Context, groupID int) ([]PlaybackItem, error) {
	var out struct {
		Items []PlaybackItem `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/groups/%d/playback-manifest", groupID), nil, &out); err != nil {
		return nil, err
	}
	for i := range out.Items {
		out.Items[i].Src = stripAccessToken(out.Items[i].Src)
		scrubImage(&out.Items[i].PosterPath)
	}
	return out.Items, nil
}
