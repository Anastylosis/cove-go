package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// ScrapeAttempt is a scrape Cove ran with a scraper for an entity and kept,
// to review and apply.
type ScrapeAttempt struct {
	ID         string `json:"id"`
	ScraperID  string `json:"scraperId"`
	EntityType Kind   `json:"entityType"`
	EntityID   *int   `json:"entityId"`
	InputKind  string `json:"inputKind"` // url, name or fragment
	// The JSON texts: the input, the result applied, the candidates of a
	// name search, and the entity before the apply.
	InputJSON            *string `json:"inputJson"`
	ResultJSON           *string `json:"resultJson"`
	CandidateResultsJSON *string `json:"candidateResultsJson"`
	EntitySnapshotJSON   *string `json:"entitySnapshotJson"`
	// Status is Success, NoMatch or Failure, with Error saying why.
	Status    string     `json:"status"`
	Error     *string    `json:"error"`
	CreatedAt time.Time  `json:"createdAt"`
	AppliedAt *time.Time `json:"appliedAt"`
}

// ScrapeAttemptCreate says what to scrape, by URL, Name or Fragment (the
// entity's known fields, to which Cove adds a video's fingerprints).
type ScrapeAttemptCreate struct {
	ScraperID  string         `json:"scraperId"`
	EntityType Kind           `json:"entityType"` // video, audio, text, image, gallery or group
	EntityID   int            `json:"entityId"`
	URL        string         `json:"url,omitempty"`
	Name       string         `json:"name,omitempty"`
	Fragment   map[string]any `json:"fragment,omitempty"`
}

// CreateScrapeAttempt runs a scrape and keeps it. A scrape that fails or
// finds nothing is kept too, with its Status.
func (c *Client) CreateScrapeAttempt(ctx context.Context, a ScrapeAttemptCreate) (*ScrapeAttempt, error) {
	kind, n := "", 0
	for k, set := range map[string]bool{"url": a.URL != "", "name": a.Name != "", "fragment": a.Fragment != nil} {
		if set {
			kind, n = k, n+1
		}
	}
	if a.ScraperID == "" || a.EntityType == "" || a.EntityID <= 0 || n != 1 {
		return nil, errors.New("cove: a scrape attempt needs a scraper, an entity, and one of URL, Name or Fragment")
	}
	body, err := mergeJSON(a, map[string]string{"inputKind": kind})
	if err != nil {
		return nil, err
	}
	var out ScrapeAttempt
	if err := c.do(ctx, http.MethodPost, "/api/scrape-attempts", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetScrapeAttempt returns one scrape attempt; a missing id gives
// [ErrNotFound].
func (c *Client) GetScrapeAttempt(ctx context.Context, id string) (*ScrapeAttempt, error) {
	if id == "" {
		return nil, errors.New("cove: a scrape attempt id is needed")
	}
	var out ScrapeAttempt
	if err := c.do(ctx, http.MethodGet, "/api/scrape-attempts/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ScrapeAttempts returns the latest attempts for an entity, newest first,
// at most limit (Cove's default, 20, when not positive; it gives at most 100).
func (c *Client) ScrapeAttempts(ctx context.Context, kind Kind, id, limit int) ([]ScrapeAttempt, error) {
	if kind == "" || id <= 0 {
		return nil, errors.New("cove: listing scrape attempts needs an entity")
	}
	q := url.Values{"entityType": {string(kind)}, "entityId": {strconv.Itoa(id)}}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	var out []ScrapeAttempt
	return out, c.do(ctx, http.MethodGet, "/api/scrape-attempts?"+q.Encode(), nil, &out)
}

// ScrapeSelection says what to do with one scraped tag or performer:
// Action is include, create or exclude.
type ScrapeSelection struct {
	Name   string          `json:"name"`
	Action SelectionAction `json:"action"`
}

// SelectionAction is what happens to one scraped name.
type SelectionAction string

// Selection actions.
const (
	SelectionInclude SelectionAction = "include" // only if the library has it
	SelectionCreate  SelectionAction = "create"
	SelectionExclude SelectionAction = "exclude"
)

// CollectionMode is what applying a scrape does to a list; an import from a
// metadata server takes a [MetadataStrategy].
type CollectionMode string

// Collection modes.
const (
	CollectionMerge   CollectionMode = "merge"
	CollectionReplace CollectionMode = "replace"
	CollectionSkip    CollectionMode = "skip"
)

// checkModes refuses a mode Cove would take for a merge.
func checkModes(modes map[string]CollectionMode) error {
	for k, m := range modes {
		if m != CollectionMerge && m != CollectionReplace && m != CollectionSkip {
			return fmt.Errorf("cove: unknown collection mode %q for %s", m, k)
		}
	}
	return nil
}

// ScrapeAttemptApply says how [Client.ApplyScrapeAttempt] writes a result.
// The zero value **writes no title, date or other single field**, merges lists
// (the studio is replaced), and creates the tags, performers and studio the
// library lacks.
type ScrapeAttemptApply struct {
	// ReplaceFields names the single fields to write, over what is there: title,
	// code, details, director, photographer, date, image; for a group name,
	// duration, director, details, date, rating, image. Cove leaves the others,
	// empty ones too.
	ReplaceFields []string `json:"replaceFields,omitempty"`
	// CollectionModes maps tags, performers, studio and urls to merge,
	// replace or skip.
	CollectionModes map[string]CollectionMode `json:"collectionModes,omitempty"`
	// The Skip… switches link only what the library has.
	SkipCreatingTags       bool `json:"-"`
	SkipCreatingPerformers bool `json:"-"`
	SkipCreatingStudio     bool `json:"-"`
	MarkOrganized          bool `json:"markOrganized,omitempty"`
	// HydratePerformers scrapes each new performer's own page too.
	HydratePerformers bool `json:"hydratePerformers,omitempty"`
	// CandidateIndex picks one of a name search's candidates.
	CandidateIndex      *int              `json:"selectedCandidateIndex,omitempty"`
	TagSelections       []ScrapeSelection `json:"tagSelections,omitempty"`
	PerformerSelections []ScrapeSelection `json:"performerSelections,omitempty"`
	// Library tags and performers to add or take off after the apply, and
	// a studio to link in place of the scraped name.
	AddTagIDs          []int `json:"addedTagIds,omitempty"`
	RemoveTagIDs       []int `json:"removedTagIds,omitempty"`
	AddPerformerIDs    []int `json:"addedPerformerIds,omitempty"`
	RemovePerformerIDs []int `json:"removedPerformerIds,omitempty"`
	LinkedStudioID     int   `json:"linkedStudioId,omitempty"`
}

// MarshalJSON sends Cove's createMissing… switches, which default to true
// there.
func (a ScrapeAttemptApply) MarshalJSON() ([]byte, error) {
	type plain ScrapeAttemptApply
	m, err := mergeJSON(plain(a), map[string]bool{
		"createMissingTags": !a.SkipCreatingTags, "createMissingPerformers": !a.SkipCreatingPerformers,
		"createMissingStudio": !a.SkipCreatingStudio,
	})
	if err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

// ApplyScrapeAttempt writes the attempt's result to its entity and returns
// the attempt. Creating an entity whose name another has gives
// [ErrConflict]; an attempt with no result to apply answers 500.
func (c *Client) ApplyScrapeAttempt(ctx context.Context, id string, a ScrapeAttemptApply) (*ScrapeAttempt, error) {
	if id == "" {
		return nil, errors.New("cove: a scrape attempt id is needed")
	}
	if err := checkModes(a.CollectionModes); err != nil {
		return nil, err
	}
	for _, s := range slices.Concat(a.TagSelections, a.PerformerSelections) {
		if s.Action != SelectionInclude && s.Action != SelectionCreate && s.Action != SelectionExclude {
			return nil, fmt.Errorf("cove: unknown action %q for %s", s.Action, s.Name)
		}
	}
	var out ScrapeAttempt
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/scrape-attempts/%s/apply", url.PathEscape(id)), a, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ScrapeRelations are scraped names matched to library entities, as
// [Client.ResolveScrapeRelations] returns them.
type ScrapeRelations struct {
	Performers []ScrapeRelation `json:"performers"`
	Tags       []ScrapeRelation `json:"tags"`
	Studios    []ScrapeRelation `json:"studios"`
}

// ScrapeRelation is a scraped name and the library entity's name it matched.
type ScrapeRelation struct {
	Input       string `json:"input"`
	MatchedName string `json:"matchedName"`
}

// ResolveScrapeRelations matches scraped names to the library's performers,
// tags and studios, by name or alias. Names that match nothing are left out.
func (c *Client) ResolveScrapeRelations(ctx context.Context, performers, tags, studios []string) (*ScrapeRelations, error) {
	if len(performers)+len(tags)+len(studios) == 0 {
		return nil, errors.New("cove: resolving needs names")
	}
	body := map[string][]string{"performers": nonNil(performers), "tags": nonNil(tags), "studios": nonNil(studios)}
	var out ScrapeRelations
	if err := c.do(ctx, http.MethodPost, "/api/scrape-attempts/resolve-relations", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
