package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
)

// MetadataServerTag is a tag entry on a metadata server.
type MetadataServerTag struct {
	Endpoint    string   `json:"endpoint"`
	ServerName  string   `json:"metadataServerName"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description *string  `json:"description"`
	Aliases     []string `json:"aliases"`
	// Research fields: Confidence (0 to 1, nil when not scored) and the
	// Signals behind it; Rejected when marked not a match; AlsoOn, the same
	// entry on other servers.
	Confidence *float64            `json:"confidence"`
	Signals    []MatchSignal       `json:"signals"`
	Rejected   bool                `json:"rejected"`
	AlsoOn     []MatchServerRecord `json:"alsoOn"`
}

// MetadataServerPerformer is a performer entry on a metadata server.
type MetadataServerPerformer struct {
	Endpoint       string   `json:"endpoint"`
	ServerName     string   `json:"metadataServerName"`
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Disambiguation *string  `json:"disambiguation"`
	Gender         *string  `json:"gender"`
	BirthDate      *string  `json:"birthDate"`
	Country        *string  `json:"country"`
	ImageURL       *string  `json:"imageUrl"`
	ImageURLs      []string `json:"imageUrls"`
	// Deleted entries may name the entry they were merged into.
	Deleted      bool     `json:"deleted"`
	MergedIntoID *string  `json:"mergedIntoId"`
	Aliases      []string `json:"aliases"`
	URLs         []string `json:"urls"`
	// Research fields: Confidence (0 to 1, nil when not scored) and the
	// Signals behind it; Rejected when marked not a match; AlsoOn, the same
	// entry on other servers.
	Confidence *float64            `json:"confidence"`
	Signals    []MatchSignal       `json:"signals"`
	Rejected   bool                `json:"rejected"`
	AlsoOn     []MatchServerRecord `json:"alsoOn"`
}

// MetadataServerStudio is a studio entry on a metadata server.
type MetadataServerStudio struct {
	Endpoint   string   `json:"endpoint"`
	ServerName string   `json:"metadataServerName"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	ImageURL   *string  `json:"imageUrl"`
	ParentName *string  `json:"parentName"`
	Aliases    []string `json:"aliases"`
	URLs       []string `json:"urls"`
	// Research fields: Confidence (0 to 1, nil when not scored) and the
	// Signals behind it; Rejected when marked not a match; AlsoOn, the same
	// entry on other servers.
	Confidence *float64            `json:"confidence"`
	Signals    []MatchSignal       `json:"signals"`
	Rejected   bool                `json:"rejected"`
	AlsoOn     []MatchServerRecord `json:"alsoOn"`
}

// MetadataStrategy says how an import treats one field.
type MetadataStrategy string

// Import strategies. A field with none is merged.
const (
	MetadataMerge     MetadataStrategy = "merge"     // fill what is empty
	MetadataOverwrite MetadataStrategy = "overwrite" // replace what is there
	MetadataIgnore    MetadataStrategy = "ignore"    // leave the field alone
)

// SearchTagMetadataServer searches Cove's metadata servers for a tag: by Term,
// or with none by the tag's linked entry, else its name. Strategy is for
// videos only and is refused here. See [Client.SearchVideoMetadataServer].
func (c *Client) SearchTagMetadataServer(ctx context.Context, id int, s MetadataSearch) ([]MetadataServerTag, error) {
	var out []MetadataServerTag
	return out, c.searchRemote(ctx, "tags", id, s, &out)
}

// SearchPerformerMetadataServer searches for a performer, as
// [Client.SearchTagMetadataServer].
func (c *Client) SearchPerformerMetadataServer(ctx context.Context, id int, s MetadataSearch) ([]MetadataServerPerformer, error) {
	var out []MetadataServerPerformer
	return out, c.searchRemote(ctx, "performers", id, s, &out)
}

// SearchStudioMetadataServer searches for a studio, as
// [Client.SearchTagMetadataServer].
func (c *Client) SearchStudioMetadataServer(ctx context.Context, id int, s MetadataSearch) ([]MetadataServerStudio, error) {
	var out []MetadataServerStudio
	return out, c.searchRemote(ctx, "studios", id, s, &out)
}

func (c *Client) searchRemote(ctx context.Context, kind string, id int, s MetadataSearch, out any) error {
	if s.Strategy != "" {
		return errors.New("cove: a search strategy applies to videos only")
	}
	q := url.Values{}
	if s.Term != "" {
		q.Set("term", s.Term)
	}
	if s.Endpoint != "" {
		q.Set("endpoint", s.Endpoint)
	}
	path := fmt.Sprintf("/api/%s/%d/metadata-server/search", kind, id)
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return c.do(ctx, http.MethodGet, path, nil, out)
}

// FetchMetadataServerTags fetches tag entries from one configured server by
// their ids, as [Client.FetchMetadataServerVideos].
func (c *Client) FetchMetadataServerTags(ctx context.Context, endpoint string, ids []string) ([]MetadataServerTag, error) {
	var out []MetadataServerTag
	return out, c.fetchRemote(ctx, "tags", endpoint, ids, &out)
}

// FetchMetadataServerPerformers fetches performer entries by their ids, as
// [Client.FetchMetadataServerVideos].
func (c *Client) FetchMetadataServerPerformers(ctx context.Context, endpoint string, ids []string) ([]MetadataServerPerformer, error) {
	var out []MetadataServerPerformer
	return out, c.fetchRemote(ctx, "performers", endpoint, ids, &out)
}

// FetchMetadataServerStudios fetches studio entries by their ids, as
// [Client.FetchMetadataServerVideos].
func (c *Client) FetchMetadataServerStudios(ctx context.Context, endpoint string, ids []string) ([]MetadataServerStudio, error) {
	var out []MetadataServerStudio
	return out, c.fetchRemote(ctx, "studios", endpoint, ids, &out)
}

// TagImport says which metadata-server entry
// [Client.ImportTagFromMetadataServer] takes.
type TagImport struct {
	Endpoint string `json:"endpoint"`
	RemoteID string `json:"tagId"`
	// AlsoOn links the same tag's entries on other servers.
	AlsoOn []MatchServerRecord `json:"alsoOn,omitempty"`
}

// ImportTagFromMetadataServer fills the tag from a metadata-server entry,
// takes the entry's name, links it, and returns the tag as saved.
func (c *Client) ImportTagFromMetadataServer(ctx context.Context, id int, imp TagImport) (*Tag, error) {
	var t Tag
	if err := c.importRemote(ctx, "tags", id, imp.Endpoint, imp.RemoteID, imp, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// MetadataStrategies says how to import each field, by name. It is sent as {} when nil: without it Cove overwrites every
// field instead of merging.
type MetadataStrategies map[string]MetadataStrategy

// MarshalJSON sends an object even for nil.
func (f MetadataStrategies) MarshalJSON() ([]byte, error) {
	if f == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(map[string]MetadataStrategy(f))
}

// PerformerImport says what [Client.ImportPerformerFromMetadataServer]
// takes from a metadata-server entry.
type PerformerImport struct {
	Endpoint string `json:"endpoint"`
	RemoteID string `json:"performerId"`
	// FieldStrategies maps a field name ("name", "image", "details", …) to
	// how it is imported; a field not named is merged: it keeps what it has
	// and is filled when empty.
	FieldStrategies MetadataStrategies `json:"fieldStrategies"`
	// ImageURL picks one of the entry's ImageURLs; anything else falls back
	// to its first image.
	ImageURL string `json:"imageUrl,omitempty"`
	// AlsoOn links the same performer's entries on other servers.
	AlsoOn []MatchServerRecord `json:"alsoOn,omitempty"`
}

// MatchServerRecord names an entry on a metadata server.
type MatchServerRecord struct {
	Endpoint   string `json:"endpoint"`
	ServerName string `json:"serverName,omitempty"`
	RemoteID   string `json:"remoteId"`
	// Confidence is from 0 to 1, nil when not scored.
	Confidence *float64 `json:"confidence,omitempty"`
}

// ImportPerformerFromMetadataServer fills the performer from a
// metadata-server entry and links it, and returns the performer as saved.
func (c *Client) ImportPerformerFromMetadataServer(ctx context.Context, id int, imp PerformerImport) (*Performer, error) {
	var p Performer
	if err := c.importRemote(ctx, "performers", id, imp.Endpoint, imp.RemoteID, imp, &p); err != nil {
		return nil, err
	}
	scrubImage(&p.ImagePath)
	return &p, nil
}

// StudioImport says what [Client.ImportStudioFromMetadataServer] takes from
// a metadata-server entry.
type StudioImport struct {
	Endpoint string `json:"endpoint"`
	RemoteID string `json:"studioId"`
	// FieldStrategies is as in [PerformerImport], except that the
	// name is replaced unless [MetadataIgnore] is given for it.
	FieldStrategies MetadataStrategies `json:"fieldStrategies"`
	// AlsoOn links the same studio's entries on other servers.
	AlsoOn []MatchServerRecord `json:"alsoOn,omitempty"`
}

// ImportStudioFromMetadataServer fills the studio from a metadata-server
// entry and links it, and returns the studio as saved.
func (c *Client) ImportStudioFromMetadataServer(ctx context.Context, id int, imp StudioImport) (*Studio, error) {
	var s Studio
	if err := c.importRemote(ctx, "studios", id, imp.Endpoint, imp.RemoteID, imp, &s); err != nil {
		return nil, err
	}
	scrubImage(&s.ImagePath)
	return &s, nil
}

// EntityOverride decides what a video import does with one studio,
// performer or tag of the entry, matched by RemoteID or Name.
type EntityOverride struct {
	RemoteID string `json:"remoteId"`
	Name     string `json:"name"`
	// Action is empty for Cove's own matching.
	Action  EntityOverrideAction `json:"action"`
	LocalID *int                 `json:"localId,omitempty"`
}

// EntityOverrideAction is what an import does with one related entity.
type EntityOverrideAction string

// Override actions.
const (
	EntityOverrideSkip     EntityOverrideAction = "skip"
	EntityOverrideCreate   EntityOverrideAction = "create"
	EntityOverrideExisting EntityOverrideAction = "existing" // use LocalID
)

// VideoImport says what [Client.ImportVideoFromMetadataServer] takes from a
// metadata-server entry. The zero value fills the fields the video leaves
// empty and adds cover, tags, performers and studio, creating what is missing.
type VideoImport struct {
	Endpoint string `json:"endpoint"`
	RemoteID string `json:"videoId"`

	SkipCover      bool `json:"-"`
	SkipTags       bool `json:"-"`
	SkipPerformers bool `json:"-"`
	SkipStudio     bool `json:"-"`
	// OverwriteExplicitCover replaces a cover someone chose; otherwise only
	// a generated one is replaced.
	OverwriteExplicitCover bool `json:"overwriteExplicitCover,omitempty"`
	// The Only… switches link only entities the library already has.
	OnlyExistingTags       bool `json:"onlyExistingTags,omitempty"`
	OnlyExistingPerformers bool `json:"onlyExistingPerformers,omitempty"`
	OnlyExistingStudio     bool `json:"onlyExistingStudio,omitempty"`
	MarkOrganized          bool `json:"markOrganized,omitempty"`

	ExcludedTagNames       []string         `json:"excludedTagNames,omitempty"`
	ExcludedPerformerNames []string         `json:"excludedPerformerNames,omitempty"`
	StudioOverride         *EntityOverride  `json:"studioOverride,omitempty"`
	PerformerOverrides     []EntityOverride `json:"performerOverrides,omitempty"`
	TagOverrides           []EntityOverride `json:"tagOverrides,omitempty"`
	// FieldStrategies maps a field name ("title", "date", …) to how it is
	// imported; a field not named is merged: it keeps what it has and is
	// filled when empty.
	FieldStrategies MetadataStrategies `json:"fieldStrategies"`
	// PerformerGenders keeps only performers of these genders, as the server
	// spells them ("Unknown" for none stated). Nil keeps all; an empty,
	// non-nil list keeps none.
	PerformerGenders         []string `json:"performerGenders,omitzero"`
	SkipSingleNamePerformers bool     `json:"skipSingleNamePerformers,omitempty"`
	// Library tags and performers to add or take off after the import.
	AddTagIDs          []int `json:"addedTagIds,omitempty"`
	RemoveTagIDs       []int `json:"removedTagIds,omitempty"`
	AddPerformerIDs    []int `json:"addedPerformerIds,omitempty"`
	RemovePerformerIDs []int `json:"removedPerformerIds,omitempty"`
	// SameSceneOn links the same scene's entries on other servers after
	// this one is applied.
	SameSceneOn []MatchServerRecord `json:"sameSceneOn,omitempty"`
	// ReplacesLinks are links this entry takes the place of; each is
	// removed from the video.
	ReplacesLinks []MatchServerRecord `json:"replacesLinks,omitempty"`
}

// MarshalJSON sends Cove's set… switches, which default to true there.
func (v VideoImport) MarshalJSON() ([]byte, error) {
	type plain VideoImport
	m, err := mergeJSON(plain(v), map[string]bool{
		"setCoverImage": !v.SkipCover, "setTags": !v.SkipTags,
		"setPerformers": !v.SkipPerformers, "setStudio": !v.SkipStudio,
	})
	if err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

// ImportVideoFromMetadataServer fills the video from a metadata-server entry
// and links it, and returns the video as saved. It needs Cove to reach the
// server.
func (c *Client) ImportVideoFromMetadataServer(ctx context.Context, id int, imp VideoImport) (*Video, error) {
	overrides := slices.Concat(imp.PerformerOverrides, imp.TagOverrides)
	if imp.StudioOverride != nil {
		overrides = append(overrides, *imp.StudioOverride)
	}
	for _, o := range overrides {
		if !slices.Contains([]EntityOverrideAction{"", EntityOverrideSkip, EntityOverrideCreate, EntityOverrideExisting}, o.Action) {
			return nil, fmt.Errorf("cove: unknown override %q for %s", o.Action, o.Name)
		}
	}
	var v Video
	if err := c.importRemote(ctx, "videos", id, imp.Endpoint, imp.RemoteID, imp, &v); err != nil {
		return nil, err
	}
	v.scrub()
	return &v, nil
}

func (c *Client) importRemote(ctx context.Context, kind string, id int, endpoint, remoteID string, body, out any) error {
	if endpoint == "" || remoteID == "" {
		return errors.New("cove: import needs an endpoint and a remote id")
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/%s/%d/metadata-server/import", kind, id), body, out)
}

// SubmitVideoDraft submits the video to the metadata server at endpoint as a
// draft, and returns the draft's id there.
func (c *Client) SubmitVideoDraft(ctx context.Context, id int, endpoint string) (string, error) {
	return c.submitDraft(ctx, "videos", id, endpoint)
}

// SubmitTagDraft submits the tag as a draft, as [Client.SubmitVideoDraft].
func (c *Client) SubmitTagDraft(ctx context.Context, id int, endpoint string) (string, error) {
	return c.submitDraft(ctx, "tags", id, endpoint)
}

// SubmitPerformerDraft submits the performer as a draft, as
// [Client.SubmitVideoDraft].
func (c *Client) SubmitPerformerDraft(ctx context.Context, id int, endpoint string) (string, error) {
	return c.submitDraft(ctx, "performers", id, endpoint)
}

// SubmitStudioDraft submits the studio as a draft, as
// [Client.SubmitVideoDraft].
func (c *Client) SubmitStudioDraft(ctx context.Context, id int, endpoint string) (string, error) {
	return c.submitDraft(ctx, "studios", id, endpoint)
}

func (c *Client) submitDraft(ctx context.Context, kind string, id int, endpoint string) (string, error) {
	if endpoint == "" {
		return "", errors.New("cove: a draft needs an endpoint")
	}
	var out struct {
		DraftID string `json:"draftId"`
	}
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/%s/%d/metadata-server/submit-draft", kind, id), map[string]string{"endpoint": endpoint}, &out)
	return out.DraftID, err
}

// SubmitVideoFingerprints submits the video's fingerprints to the metadata
// server at endpoint, for the entry the video is linked to there.
func (c *Client) SubmitVideoFingerprints(ctx context.Context, id int, endpoint string) error {
	if endpoint == "" {
		return errors.New("cove: submitting fingerprints needs an endpoint")
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/metadata-server/submit-fingerprints", id), map[string]string{"endpoint": endpoint}, nil)
}

// MetadataServerBatch picks the entities a batch match runs over: IDs, or
// every entity matching Criteria with All set. Cove ignores a criterion it does
// not know, so a misspelt one runs over the whole library: count what the same
// criteria find first.
type MetadataServerBatch struct {
	Endpoint string         `json:"endpoint"`
	IDs      []int          `json:"ids,omitempty"`
	All      bool           `json:"selectAll,omitempty"`
	Criteria map[string]any `json:"filter,omitempty"` // Cove's filter for the kind
	// Refresh matches again the entities already linked to the server.
	Refresh       bool     `json:"refreshAlreadyTagged,omitempty"`
	ExcludeFields []string `json:"excludeFields,omitempty"`
	// MinConfidence is the percentage a candidate must reach to be applied;
	// nil uses Cove's setting.
	MinConfidence *int `json:"minConfidence,omitempty"`
	// SkipParents, for studios, leaves out creating the parents found.
	SkipParents bool `json:"-"`
	// Sources are the servers a research run asks, by endpoint or name, in
	// order of preference. A batch asks Endpoint alone and ignores them.
	Sources []string `json:"sources,omitempty"`
}

// StartTagMetadataServerBatch matches tags against a metadata server in a
// background job, linking and filling each one found, and returns the job
// id.
func (c *Client) StartTagMetadataServerBatch(ctx context.Context, b MetadataServerBatch) (string, error) {
	return c.startBatch(ctx, "tags", b, b)
}

// StartPerformerMetadataServerBatch matches performers, as
// [Client.StartTagMetadataServerBatch].
func (c *Client) StartPerformerMetadataServerBatch(ctx context.Context, b MetadataServerBatch) (string, error) {
	return c.startBatch(ctx, "performers", b, b)
}

// StartStudioMetadataServerBatch matches studios, as
// [Client.StartTagMetadataServerBatch]. Cove creates the parent studios it
// finds unless SkipParents is set.
func (c *Client) StartStudioMetadataServerBatch(ctx context.Context, b MetadataServerBatch) (string, error) {
	body, err := mergeJSON(b, map[string]bool{"createParentStudios": !b.SkipParents})
	if err != nil {
		return "", err
	}
	return c.startBatch(ctx, "studios", b, body)
}

func (c *Client) startBatch(ctx context.Context, kind string, b MetadataServerBatch, body any) (string, error) {
	if b.Endpoint == "" || (len(b.IDs) == 0 && !b.All) {
		return "", errors.New("cove: a batch needs an endpoint, and ids or All")
	}
	return c.startJob(ctx, "/api/"+kind+"/metadata-server/batch-tag", body)
}
