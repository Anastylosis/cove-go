package cove

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Group is a Cove group: an ordered set of videos and other items, static
// or, when Kind is "dynamic", filled by a saved query.
type Group struct {
	ID                   int            `json:"id"`
	Name                 string         `json:"name"`
	Aliases              *string        `json:"aliases"` // one string, as Cove stores it
	Date                 *string        `json:"date"`
	StudioID             *int           `json:"studioId"`
	StudioName           *string        `json:"studioName"`
	Director             *string        `json:"director"`
	Description          *string        `json:"description"`
	URLs                 []string       `json:"urls"`
	Tags                 []Tag          `json:"tags"`
	Kind                 GroupKind      `json:"kind"`
	IsCompilation        bool           `json:"isCompilation"`
	ShowInVideoLists     bool           `json:"showInVideoLists"`
	AllowedHostTypes     []Kind         `json:"allowedHostTypes"`
	SortOrder            int            `json:"sortOrder"`
	QuerySourceKey       *string        `json:"querySourceKey"`
	QueryJSON            *string        `json:"queryJson"`
	LastResolvedAt       *time.Time     `json:"lastResolvedAt"`
	CachedItemCount      *int           `json:"cachedItemCount"`
	CustomFields         map[string]any `json:"customFields"`
	FrontImagePath       *string        `json:"frontImagePath"`
	BackImagePath        *string        `json:"backImagePath"`
	VideoCount           int            `json:"videoCount"`
	ItemCount            int            `json:"itemCount"`
	SubGroupCount        int            `json:"subGroupCount"`
	ContainingGroupCount int            `json:"containingGroupCount"`
	ImageCount           int            `json:"imageCount"`
	AudioCount           int            `json:"audioCount"`
	TextCount            int            `json:"textCount"`
	GalleryCount         int            `json:"galleryCount"`
	PerformerCount       int            `json:"performerCount"`
	StudioCount          int            `json:"studioCount"`
	TagItemCount         int            `json:"tagItemCount"`
	FaceCount            int            `json:"faceCount"`
	SegmentCount         int            `json:"segmentCount"`
	CreatedAt            time.Time      `json:"createdAt"`
	UpdatedAt            time.Time      `json:"updatedAt"`
	// OrderIndexInParent is the group's place in the group listing it as a
	// sub-group.
	OrderIndexInParent *int `json:"orderIndexInParent"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Lists leave it out.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

func (g *Group) scrub() {
	scrubImage(&g.FrontImagePath)
	scrubImage(&g.BackImagePath)
}

// GroupKind says how a group gets its items.
type GroupKind string

// Group kinds.
const (
	GroupStatic  GroupKind = "static"  // items added by hand
	GroupDynamic GroupKind = "dynamic" // items from a saved query
)

// GroupCreate is a new group. Empty fields are not sent.
type GroupCreate struct {
	Name         string         `json:"name"`
	Aliases      string         `json:"aliases,omitempty"` // one string, as Cove stores it
	Date         string         `json:"date,omitempty"`
	StudioID     int            `json:"studioId,omitempty"`
	Director     string         `json:"director,omitempty"`
	Description  string         `json:"description,omitempty"`
	Rating       int            `json:"rating,omitempty"` // 1 to 100; 0 is not sent
	URLs         []string       `json:"urls,omitempty"`
	TagIDs       []int          `json:"tagIds,omitempty"`
	CustomFields map[string]any `json:"customFields,omitempty"`
	// Kind is static unless set; a dynamic group takes its items from
	// QuerySourceKey (see [Client.DynamicGroupSources]) and QueryJSON. An
	// unknown source is refused, and so is a query without the kind.
	Kind             GroupKind `json:"kind,omitempty"`
	QuerySourceKey   string    `json:"querySourceKey,omitempty"`
	QueryJSON        string    `json:"queryJson,omitempty"`
	ShowInVideoLists bool      `json:"showInVideoLists,omitempty"`
	// AllowedHostTypes limits the kinds of item the group takes.
	AllowedHostTypes []Kind `json:"allowedHostTypes,omitempty"`
	SortOrder        int    `json:"sortOrder,omitempty"`
}

// GroupUpdate changes a group, by the rules of [VideoUpdate]: nil leaves a
// field, a set list replaces it, blank strings are refused and clearing goes
// through [Client.ClearGroupFields].
type GroupUpdate struct {
	Name        *string `json:"name,omitempty"`
	Aliases     *string `json:"aliases,omitempty"`
	Date        *string `json:"date,omitempty"`
	StudioID    *int    `json:"studioId,omitempty"`
	Director    *string `json:"director,omitempty"`
	Description *string `json:"description,omitempty"`
	// Rating is 0 to 100, the rating of the user behind the token or login.
	Rating *int `json:"rating,omitempty"`
	// Setting Kind to static drops the query. GroupDynamic needs a QuerySourceKey
	// Cove has, and a query needs GroupDynamic, also for a group that is one.
	Kind             *GroupKind `json:"kind,omitempty"`
	QuerySourceKey   *string    `json:"querySourceKey,omitempty"`
	QueryJSON        *string    `json:"queryJson,omitempty"`
	ShowInVideoLists *bool      `json:"showInVideoLists,omitempty"`
	SortOrder        *int       `json:"sortOrder,omitempty"`

	URLs             []string `json:"urls,omitzero"`
	TagIDs           []int    `json:"tagIds,omitzero"`
	AllowedHostTypes []Kind   `json:"allowedHostTypes,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// GroupField names a field [Client.ClearGroupFields] can empty.
type GroupField string

// Clearable group fields. All but aliases can be cleared in bulk too.
const (
	GroupFieldAliases     GroupField = "aliases"
	GroupFieldDate        GroupField = "date"
	GroupFieldStudio      GroupField = "studioId"
	GroupFieldDirector    GroupField = "director"
	GroupFieldDescription GroupField = "description"
)

// GroupBulkUpdate changes many groups at once, by the rules of
// [TagBulkUpdate].
type GroupBulkUpdate struct {
	StudioID         *int         `json:"studioId,omitempty"`
	Date             *string      `json:"date,omitempty"`
	Director         *string      `json:"director,omitempty"`
	Description      *string      `json:"description,omitempty"`
	ShowInVideoLists *bool        `json:"showInVideoLists,omitempty"`
	Rating           *int         `json:"rating,omitempty"` // 1 to 100, per user
	TagIDs           []int        `json:"tagIds,omitzero"`
	TagMode          BulkMode     `json:"tagMode,omitempty"`
	Clear            []GroupField `json:"clearFields,omitempty"`
}

// GroupFilter picks groups for [Client.FindGroups]. The zero value matches
// every group.
type GroupFilter struct {
	NameIncludes string    // a substring of the name, case-insensitively
	Kind         GroupKind // static or dynamic
	StudioIDs    []int     // from any of these studios
	TagIDs       []int     // with any of these tags
	// Criteria passes any of Cove's group criteria as they are, merged in
	// last, as for [VideoFilter.Criteria].
	Criteria map[string]any
}

func (f GroupFilter) object() (map[string]any, error) {
	o := map[string]any{}
	if f.NameIncludes != "" {
		o["nameCriterion"] = stringCriterion{Value: f.NameIncludes, Modifier: "includes"}
	}
	if f.Kind != "" && f.Kind != GroupStatic && f.Kind != GroupDynamic {
		return nil, fmt.Errorf("cove: unknown group kind %q", f.Kind) // Cove would match every group
	}
	if f.Kind != "" {
		o["kindCriterion"] = stringCriterion{Value: string(f.Kind), Modifier: "equals"}
	}
	if len(f.StudioIDs) > 0 {
		o["studiosCriterion"] = multiIDCriterion{Value: f.StudioIDs, Modifier: "includes"}
	}
	if len(f.TagIDs) > 0 {
		o["tagsCriterion"] = multiIDCriterion{Value: f.TagIDs, Modifier: "includes"}
	}
	for k, v := range f.Criteria {
		o[k] = v
	}
	return o, nil
}

// GetGroup returns one group by id; a missing id gives [ErrNotFound].
func (c *Client) GetGroup(ctx context.Context, id int) (*Group, error) {
	return c.groupCall(ctx, http.MethodGet, fmt.Sprintf("/api/groups/%d", id), nil)
}

// CreateGroup creates a group and returns it as saved.
func (c *Client) CreateGroup(ctx context.Context, g GroupCreate) (*Group, error) {
	if err := checkRating(&g.Rating); err != nil {
		return nil, err
	}
	if strings.TrimSpace(g.Name) == "" {
		return nil, errors.New("cove: a group needs a name")
	}
	if g.Kind == GroupDynamic {
		if err := c.checkGroupSource(ctx, g.QuerySourceKey); err != nil {
			return nil, err
		}
	} else if g.QuerySourceKey != "" || g.QueryJSON != "" {
		return nil, errors.New("cove: a group with a query needs Kind GroupDynamic") // Cove would drop the query
	}
	return c.groupCall(ctx, http.MethodPost, "/api/groups", g)
}

// UpdateGroup applies u and returns the group as Cove saved it.
func (c *Client) UpdateGroup(ctx context.Context, id int, u GroupUpdate) (*Group, error) {
	if err := checkRating(u.Rating); err != nil {
		return nil, err
	}
	if err := refuseBlank("ClearGroupFields", map[string]*string{"name": u.Name, "aliases": u.Aliases,
		"date": u.Date, "director": u.Director, "description": u.Description}); err != nil {
		return nil, err
	}
	if u.Kind != nil && *u.Kind == GroupDynamic {
		var key string
		if u.QuerySourceKey != nil {
			key = *u.QuerySourceKey
		}
		if err := c.checkGroupSource(ctx, key); err != nil {
			return nil, err
		}
	} else if u.QuerySourceKey != nil || u.QueryJSON != nil {
		return nil, errors.New("cove: a group with a query needs Kind GroupDynamic") // Cove would drop it for a static group
	}
	return c.groupCall(ctx, http.MethodPut, fmt.Sprintf("/api/groups/%d", id), u)
}

var groupClearable = []GroupField{GroupFieldAliases, GroupFieldDate, GroupFieldStudio, GroupFieldDirector, GroupFieldDescription}

// ClearGroupFields empties the named fields in one request.
func (c *Client) ClearGroupFields(ctx context.Context, id int, fields ...GroupField) (*Group, error) {
	body, err := clearBody("group", groupClearable, fields)
	if err != nil {
		return nil, err
	}
	return c.groupCall(ctx, http.MethodPut, fmt.Sprintf("/api/groups/%d", id), body)
}

func (c *Client) groupCall(ctx context.Context, method, path string, body any) (*Group, error) {
	var g Group
	if err := c.do(ctx, method, path, body, &g); err != nil {
		return nil, err
	}
	g.scrub()
	return &g, nil
}

// DeleteGroup deletes a group, not its items' media. A built-in group gives
// [ErrConflict].
func (c *Client) DeleteGroup(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/groups/%d", id), nil, nil)
}

// DeleteGroups deletes groups in a background job and returns its id. The job
// skips a built-in group: see [Job.UnitsSkipped].
func (c *Client) DeleteGroups(ctx context.Context, ids []int) (string, error) {
	return c.bulkDelete(ctx, "groups", ids)
}

// BulkUpdateGroups applies u to every group in ids and returns how many
// there were: an id that does not exist is skipped.
func (c *Client) BulkUpdateGroups(ctx context.Context, ids []int, u GroupBulkUpdate) (int, error) {
	if err := checkRating(u.Rating); err != nil {
		return 0, err
	}
	if err := refuseBlank("Clear", map[string]*string{"date": u.Date, "director": u.Director, "description": u.Description}); err != nil {
		return 0, err
	}
	if _, err := clearBody("group", groupClearable[1:], u.Clear); err != nil {
		return 0, err
	}
	return c.bulkUpdate(ctx, "groups", ids, u)
}

// FindGroups returns one page of groups plus
// the total count, oldest first.
func (c *Client) FindGroups(ctx context.Context, f GroupFilter, o ListOptions) ([]Group, int, error) {
	filter, err := f.object()
	if err != nil {
		return nil, 0, err
	}
	gs, total, err := findItems[Group](ctx, c, KindGroup, filter, o)
	for i := range gs {
		gs[i].scrub()
	}
	return gs, total, err
}

// FindAllGroups returns every group matching f, oldest first. On an error the
// pages already read are returned with it.
func (c *Client) FindAllGroups(ctx context.Context, f GroupFilter) ([]Group, error) {
	return findAllPages(func(pageNum int) ([]Group, int, error) { return c.FindGroups(ctx, f, ListOptions{Page: pageNum}) })
}

// FindGroupByName returns the group with exactly this name, ignoring case.
// No match gives [ErrNotFound].
func (c *Client) FindGroupByName(ctx context.Context, name string) (*Group, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("cove: group lookup needs a name")
	}
	name = strings.TrimSpace(name)
	gs, err := c.FindAllGroups(ctx, GroupFilter{NameIncludes: name})
	if err != nil {
		return nil, fmt.Errorf("cove: find group %q: %w", name, err)
	}
	if g, ok := pickNamed(gs, name, func(g Group) []string { return []string{g.Name} }); ok {
		return g, nil
	}
	return nil, ErrNotFound
}

// ReorderGroups gives the groups consecutive sort orders from start, in
// the order listed.
func (c *Client) ReorderGroups(ctx context.Context, ids []int, start int) error {
	if len(ids) == 0 {
		return errors.New("cove: reordering needs groups")
	}
	return c.do(ctx, http.MethodPut, "/api/groups/reorder", map[string]any{"ids": ids, "startIndex": start}, nil)
}

// DynamicGroupSource is a query a dynamic group can take its items from.
type DynamicGroupSource struct {
	Key         string `json:"key"`
	DisplayName string `json:"displayName"`
}

// DynamicGroupSources returns the queries dynamic groups can use.
func (c *Client) DynamicGroupSources(ctx context.Context) ([]DynamicGroupSource, error) {
	var out []DynamicGroupSource
	return out, c.do(ctx, http.MethodGet, "/api/groups/dynamic-sources", nil, &out)
}

// GroupQuery is a dynamic group's query.
type GroupQuery struct {
	SourceKey string `json:"querySourceKey"`
	JSON      string `json:"queryJson,omitempty"`
	// CacheTTL is how long, in seconds, Cove keeps the resolved items.
	CacheTTL *int `json:"cacheTtlSec,omitempty"`
}

// SetGroupQuery makes the group dynamic with this query. The group keeps the
// items it had, unseen, until [Client.SnapshotGroup] replaces them. A source
// key not in [Client.DynamicGroupSources] is refused: Cove would take it and
// find nothing.
func (c *Client) SetGroupQuery(ctx context.Context, id int, q GroupQuery) error {
	if err := c.checkGroupSource(ctx, q.SourceKey); err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, fmt.Sprintf("/api/groups/%d/query", id), q, nil)
}

// checkGroupSource refuses a source key Cove does not have. Cove ignores its case.
func (c *Client) checkGroupSource(ctx context.Context, key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("cove: a group query needs a source key")
	}
	sources, err := c.DynamicGroupSources(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(sources, func(s DynamicGroupSource) bool { return strings.EqualFold(s.Key, strings.TrimSpace(key)) }) {
		return fmt.Errorf("cove: no dynamic group source %q", key)
	}
	return nil
}

// SnapshotGroup turns a dynamic group into a static one holding the items
// its query resolves to now. Items added by hand before it became dynamic are
// gone. A static or missing group is left as it is, without an error.
func (c *Client) SnapshotGroup(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/groups/%d/snapshot", id), nil, nil)
}

// SubGroups returns the groups the group contains, in their order, each
// with [Group.OrderIndexInParent]. A missing group has none.
func (c *Client) SubGroups(ctx context.Context, id int) ([]Group, error) {
	return c.groupList(ctx, fmt.Sprintf("/api/groups/%d/subgroups", id))
}

// ContainingGroups returns the groups that contain the group. A missing
// group has none.
func (c *Client) ContainingGroups(ctx context.Context, id int) ([]Group, error) {
	return c.groupList(ctx, fmt.Sprintf("/api/groups/%d/containinggroups", id))
}

func (c *Client) groupList(ctx context.Context, path string) ([]Group, error) {
	var out []Group
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].scrub()
	}
	return out, nil
}

// SubGroupOptions place a sub-group, with an optional Description. Position
// (nil appends) is stored as it is, moving nothing: where an item has the same
// place, the item comes first. [Client.ReorderGroupContents] puts them in order.
type SubGroupOptions struct {
	Position    *int   `json:"orderIndex,omitempty"`
	Description string `json:"description,omitempty"`
}

// AddSubGroup puts subID in the group. A group already holding it gives
// [ErrConflict]; Cove refuses a group in itself and a direct cycle.
func (c *Client) AddSubGroup(ctx context.Context, id, subID int, o SubGroupOptions) error {
	body, err := mergeJSON(o, map[string]int{"subGroupId": subID})
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/groups/%d/subgroups", id), body, nil)
}

// RemoveSubGroup takes subID out of the group.
func (c *Client) RemoveSubGroup(ctx context.Context, id, subID int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/groups/%d/subgroups/%d", id, subID), nil, nil)
}

// ReorderSubGroups puts the listed sub-groups in this order among the places
// sub-groups hold; items stay where they are. Cove ignores an id that is not a
// sub-group of this one.
func (c *Client) ReorderSubGroups(ctx context.Context, id int, subIDs []int) error {
	if len(subIDs) == 0 {
		return errors.New("cove: reordering needs sub-groups")
	}
	return c.do(ctx, http.MethodPut, fmt.Sprintf("/api/groups/%d/subgroups/reorder", id), map[string]any{"subGroupIds": subIDs}, nil)
}

// appendIndex asks Cove to put a new item last: it clamps positions.
const appendIndex = math.MaxInt32
