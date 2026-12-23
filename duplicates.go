package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"
)

// Duplicate search match types.
const (
	// MatchFingerprint groups byte-identical files (same oshash or md5).
	MatchFingerprint DuplicateMatch = "fingerprint"
	// MatchPhash groups files with the same perceptual hash: transcodes and
	// remuxes of one video, not cuts.
	MatchPhash    DuplicateMatch = "phash"
	MatchTitle    DuplicateMatch = "title"    // videos of the same title
	MatchRemoteID DuplicateMatch = "remoteId" // linked to the same metadata-server entry
	MatchFiles    DuplicateMatch = "files"    // files of one video; groups hold files, not videos
)

// DuplicateMatch says what makes videos duplicates.
type DuplicateMatch string

// DuplicateSearchOptions is the request for [Client.StartDuplicateSearch].
type DuplicateSearchOptions struct {
	// MatchType is one of the Match… constants. Cove treats an unknown one as
	// fingerprint, so anything else is refused.
	MatchType DuplicateMatch `json:"matchType"`
	// Distance is the phash Hamming distance allowed, at most this many bits
	// and capped at 16 by Cove. Groups are transitive: A near B and B near C
	// put all three together.
	Distance int `json:"distance"`
	// DurationDiff is the duration difference allowed, in seconds; 0 is
	// strict. It is always sent: Cove reads a missing one as a tolerance.
	DurationDiff float64 `json:"durationDiff"`
	// IncludePaths and ExcludePaths limit the search to, or keep it out of,
	// server paths.
	IncludePaths    []string `json:"includePaths,omitempty"`
	ExcludePaths    []string `json:"excludePaths,omitempty"`
	MinimumDuration float64  `json:"minimumDuration,omitempty"`
	// KeeperRules decide which videos of a group to keep, in order; nil
	// uses Cove's defaults (resolution, duration, bitrate, metadata,
	// engagement, oldest).
	KeeperRules []KeeperRule `json:"keeperRules,omitempty"`
}

// KeeperRuleType is what a [KeeperRule] prefers.
type KeeperRuleType string

// Keeper rules.
const (
	KeepResolution   KeeperRuleType = "resolution"
	KeepBitrate      KeeperRuleType = "bitrate"
	KeepFramerate    KeeperRuleType = "framerate"
	KeepDuration     KeeperRuleType = "duration"
	KeepSizeLargest  KeeperRuleType = "size-largest"
	KeepSizeSmallest KeeperRuleType = "size-smallest"
	KeepCodec        KeeperRuleType = "codec" // Values in order of preference
	KeepPath         KeeperRuleType = "path"  // Values in order of preference
	KeepMetadata     KeeperRuleType = "metadata"
	KeepEngagement   KeeperRuleType = "engagement"
	KeepOrganized    KeeperRuleType = "organized"
	KeepDateOldest   KeeperRuleType = "date-oldest"
	KeepDateNewest   KeeperRuleType = "date-newest"
)

// KeeperRule is one rule for choosing which duplicates to keep (see docs/usage.md#choosing-keepers-and-resolving).
type KeeperRule struct {
	Type   KeeperRuleType `json:"type"`
	Values []string       `json:"values,omitempty"`
}

// DuplicateSearchStarted is Cove's answer to a new search.
type DuplicateSearchStarted struct {
	SearchID string `json:"searchId"`
	JobID    string `json:"jobId"`
	// CandidateCount is 0 whatever the library holds (Cove 1.9.0).
	CandidateCount int `json:"candidateCount"`
}

// StartDuplicateSearch starts a background search. Wait for JobID with
// [Client.WaitJob], then read [Client.DuplicateGroups]. Cove keeps a search
// for seven days; [Client.DeleteDuplicateSearch] drops it sooner.
func (c *Client) StartDuplicateSearch(ctx context.Context, s DuplicateSearchOptions) (*DuplicateSearchStarted, error) {
	if !slices.Contains([]DuplicateMatch{MatchFingerprint, MatchPhash, MatchTitle, MatchRemoteID, MatchFiles}, s.MatchType) {
		return nil, fmt.Errorf("cove: unknown duplicate match type %q", s.MatchType)
	}
	var out DuplicateSearchStarted
	if err := c.do(ctx, http.MethodPost, "/api/videos/duplicate-searches", s, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DuplicateGroupStatus is how far a group is with being resolved.
type DuplicateGroupStatus string

// Duplicate group statuses. [Client.DuplicateGroups] gives the failed groups
// with the unresolved, and those in processing with the queued.
const (
	DuplicateGroupUnresolved DuplicateGroupStatus = "unresolved"
	DuplicateGroupQueued     DuplicateGroupStatus = "queued"
	DuplicateGroupProcessing DuplicateGroupStatus = "processing" // as DuplicateGroupQueued for DuplicateGroups
	DuplicateGroupResolved   DuplicateGroupStatus = "resolved"
	DuplicateGroupIgnored    DuplicateGroupStatus = "ignored"
	DuplicateGroupFailed     DuplicateGroupStatus = "failed"
	DuplicateGroupAny        DuplicateGroupStatus = "all" // only for DuplicateGroups
)

// DuplicateGroup is a set of videos Cove thinks are the same.
type DuplicateGroup struct {
	ID       int                  `json:"id"`
	Position int                  `json:"position"`
	Status   DuplicateGroupStatus `json:"status"`
	// Videos are complete, as [Client.GetVideo] gives, but without
	// fingerprints.
	Videos []Video `json:"videos"`
	// KeepVideoIDs are the videos to keep, by the keeper rules or a choice
	// ([Client.SetDuplicateKeepers]); DecisionSource says which.
	KeepVideoIDs     []int             `json:"keepVideoIds"`
	DecisionSource   *string           `json:"decisionSource"`
	DecisionRule     *string           `json:"decisionRule"`
	FileIDs          []int             `json:"fileIds"`
	KeepFileIDs      []int             `json:"keepFileIds"`
	ReclaimableBytes int64             `json:"reclaimableBytes"`
	ResolutionAction *ResolutionAction `json:"resolutionAction"` // remove or merge, once queued
	DeleteFiles      bool              `json:"deleteFiles"`
	Error            *string           `json:"error"`
	ResolvedAt       *time.Time        `json:"resolvedAt"`
	RemovedVideos    int               `json:"removedVideoCount"`
	RemovedBytes     int64             `json:"removedBytes"`
	// KeptElsewhereVideoIDs are kept videos another group also holds.
	KeptElsewhereVideoIDs []int         `json:"keptElsewhereVideoIds"`
	FileHandling          *FileHandling `json:"fileHandling"` // remove or attach, once queued
}

// VideoIDs returns the ids of the group's videos.
func (g DuplicateGroup) VideoIDs() []int {
	ids := make([]int, len(g.Videos))
	for i, v := range g.Videos {
		ids[i] = v.ID
	}
	return ids
}

// DuplicateSearch is the state of a search.
type DuplicateSearch struct {
	ID                  string               `json:"id"`
	JobID               *string              `json:"jobId"`
	MatchType           DuplicateMatch       `json:"matchType"`
	Distance            int                  `json:"distance"`
	DurationDiff        float64              `json:"durationDiff"`
	IncludePaths        []string             `json:"includePaths"`
	ExcludePaths        []string             `json:"excludePaths"`
	MinimumDuration     float64              `json:"minimumDuration"`
	KeeperRules         []KeeperRule         `json:"keeperRules"`
	Status              string               `json:"status"`
	Error               *string              `json:"error"`
	CandidateCount      int                  `json:"candidateCount"`
	GroupCount          int                  `json:"groupCount"`
	VideoCount          int                  `json:"videoCount"`
	Counts              DuplicateGroupCounts `json:"counts"`
	ReclaimableBytes    int64                `json:"reclaimableBytes"`
	RemovableVideoCount int                  `json:"removableVideoCount"`
	RemovedBytes        int64                `json:"removedBytes"`
	RemovedVideoCount   int                  `json:"removedVideoCount"`
	// AttachedVideoCount is the part of RemovedVideoCount merged with its
	// files attached.
	AttachedVideoCount int        `json:"attachedVideoCount"`
	ResolutionJobID    *string    `json:"resolutionJobId"`
	CreatedAt          time.Time  `json:"createdAt"`
	StartedAt          *time.Time `json:"startedAt"`
	CompletedAt        *time.Time `json:"completedAt"`
	ExpiresAt          time.Time  `json:"expiresAt"`
}

// DuplicateGroupCounts counts a search's groups by state.
type DuplicateGroupCounts struct {
	Unresolved int `json:"unresolved"`
	Queued     int `json:"queued"`
	Resolved   int `json:"resolved"`
	Ignored    int `json:"ignored"`
	Failed     int `json:"failed"`
}

// GetDuplicateSearch returns a search's state; an expired or unknown id gives
// [ErrNotFound].
func (c *Client) GetDuplicateSearch(ctx context.Context, searchID string) (*DuplicateSearch, error) {
	if searchID == "" {
		return nil, errors.New("cove: empty search id")
	}
	var out DuplicateSearch
	if err := c.do(ctx, http.MethodGet, "/api/videos/duplicate-searches/"+url.PathEscape(searchID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DuplicateGroups returns the groups of a finished search with a status, in
// Cove's order. "" is [DuplicateGroupUnresolved].
func (c *Client) DuplicateGroups(ctx context.Context, searchID string, status DuplicateGroupStatus) ([]DuplicateGroup, error) {
	if searchID == "" {
		return nil, errors.New("cove: empty search id")
	}
	// Cove takes an unknown one as unresolved.
	if !slices.Contains([]DuplicateGroupStatus{"", DuplicateGroupUnresolved, DuplicateGroupQueued, DuplicateGroupProcessing, DuplicateGroupResolved, DuplicateGroupIgnored, DuplicateGroupFailed, DuplicateGroupAny}, status) {
		return nil, fmt.Errorf("cove: no duplicate groups by status %q", status)
	}
	if status == DuplicateGroupProcessing {
		status = DuplicateGroupQueued // Cove gives both for it
	}
	want := ""
	if status != "" {
		want = "&status=" + string(status)
	}
	const perPage = 100
	var out []DuplicateGroup
	for pageNum := 1; ; pageNum++ {
		var p page[DuplicateGroup]
		path := fmt.Sprintf("/api/videos/duplicate-searches/%s/groups?page=%d&perPage=%d", url.PathEscape(searchID), pageNum, perPage) + want
		if err := c.do(ctx, http.MethodGet, path, nil, &p); err != nil {
			return out, err
		}
		for i := range p.Items {
			for j := range p.Items[i].Videos {
				p.Items[i].Videos[j].scrub()
			}
		}
		out = append(out, p.Items...)
		if len(p.Items) == 0 || len(out) >= p.TotalCount {
			return out, nil
		}
	}
}

// DeleteDuplicateSearch drops a search and its groups.
func (c *Client) DeleteDuplicateSearch(ctx context.Context, searchID string) error {
	if searchID == "" {
		return errors.New("cove: empty search id")
	}
	return c.do(ctx, http.MethodDelete, "/api/videos/duplicate-searches/"+url.PathEscape(searchID), nil, nil)
}

// DuplicateSearchSummary is a search in [Client.DuplicateSearches].
type DuplicateSearchSummary struct {
	ID              string         `json:"id"`
	MatchType       DuplicateMatch `json:"matchType"`
	Distance        int            `json:"distance"`
	Status          string         `json:"status"`
	GroupCount      int            `json:"groupCount"`
	VideoCount      int            `json:"videoCount"`
	UnresolvedCount int            `json:"unresolvedCount"`
	Scoped          bool           `json:"scoped"` // limited to some paths
	CreatedAt       time.Time      `json:"createdAt"`
	CompletedAt     *time.Time     `json:"completedAt"`
}

// DuplicateSearches returns the latest searches the user can see, newest
// first, at most limit (Cove's default, 10, when not positive).
func (c *Client) DuplicateSearches(ctx context.Context, limit int) ([]DuplicateSearchSummary, error) {
	path := "/api/videos/duplicate-searches"
	if limit > 0 {
		path += fmt.Sprintf("?limit=%d", limit)
	}
	var out []DuplicateSearchSummary
	return out, c.do(ctx, http.MethodGet, path, nil, &out)
}

func groupPath(searchID string, groupID int, rest string) (string, error) {
	if searchID == "" {
		return "", errors.New("cove: empty search id")
	}
	return fmt.Sprintf("/api/videos/duplicate-searches/%s/groups/%d%s", url.PathEscape(searchID), groupID, rest), nil
}

// DuplicateKeepers are what to keep of a group: videos or, in a [MatchFiles]
// search, files.
type DuplicateKeepers struct {
	VideoIDs []int
	FileIDs  []int
}

// SetDuplicateKeepers chooses what to keep of a group. The search must be finished; a
// running one gives [ErrConflict].
func (c *Client) SetDuplicateKeepers(ctx context.Context, searchID string, groupID int, keep DuplicateKeepers) error {
	path, err := groupPath(searchID, groupID, "")
	if err != nil {
		return err
	}
	body := map[string]any{"keepVideoIds": append([]int{}, keep.VideoIDs...)}
	if len(keep.FileIDs) > 0 {
		body["keepFileIds"] = keep.FileIDs
	}
	return c.do(ctx, http.MethodPatch, path, body, nil)
}

// IgnoreDuplicateGroup sets a group aside, so resolving skips it.
func (c *Client) IgnoreDuplicateGroup(ctx context.Context, searchID string, groupID int) error {
	path, err := groupPath(searchID, groupID, "/ignore")
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, path, nil, nil)
}

// RestoreDuplicateGroup brings back a group set aside.
func (c *Client) RestoreDuplicateGroup(ctx context.Context, searchID string, groupID int) error {
	path, err := groupPath(searchID, groupID, "/ignore")
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// KeeperSelection reapplies keeper rules to a finished search.
type KeeperSelection struct {
	Rules []KeeperRule `json:"rules"`
	// GroupIDs limits it to some groups; nil means all, and an empty list is
	// refused.
	GroupIDs []int `json:"groupIds,omitempty"`
	// OverwriteManual replaces choices made with SetDuplicateKeepers too.
	OverwriteManual bool `json:"overwriteManual,omitempty"`
}

// KeepersSelected counts the groups [Client.SelectDuplicateKeepers] went
// through.
type KeepersSelected struct {
	Updated int `json:"updatedGroupCount"` // the rules applied to
	Changed int `json:"changedGroupCount"` // of those, with another keeper now
}

// SelectDuplicateKeepers applies keeper rules to a finished search's groups.
func (c *Client) SelectDuplicateKeepers(ctx context.Context, searchID string, sel KeeperSelection) (*KeepersSelected, error) {
	if searchID == "" || len(sel.Rules) == 0 {
		return nil, errors.New("cove: selecting keepers needs a search id and rules")
	}
	if sel.GroupIDs != nil && len(sel.GroupIDs) == 0 {
		return nil, errors.New("cove: no groups to select keepers in; nil means all")
	}
	return itemCall[KeepersSelected](ctx, c, http.MethodPost, "/api/videos/duplicate-searches/"+url.PathEscape(searchID)+"/auto-select", sel)
}

// ResolutionAction is what happens to the videos of a group not kept.
type ResolutionAction string

// Resolution actions.
const (
	ResolveRemove ResolutionAction = "remove" // the default
	ResolveMerge  ResolutionAction = "merge"  // into the one kept
)

// DuplicateResolution says how to resolve groups: Action "remove" (the
// default) deletes the videos not kept; "merge" merges them into the kept
// one, with Metadata as for [Client.MergeVideos].
type DuplicateResolution struct {
	GroupIDs    []int            `json:"groupIds"`
	Action      ResolutionAction `json:"action,omitempty"`
	DeleteFiles bool             `json:"deleteFiles,omitempty"`
	Metadata    *MergeMetadata   `json:"metadata,omitempty"`
	// FileHandling "attach" moves the merged copies' files onto the kept
	// video instead of removing them; it needs Action "merge" and no
	// DeleteFiles. Empty or "remove" removes them.
	FileHandling FileHandling `json:"fileHandling,omitempty"`
	// KeepGenerated keeps what Cove generated for the videos removed
	// (previews, sprites, …), which it deletes by default.
	KeepGenerated bool `json:"-"`
}

// MarshalJSON sends Cove's deleteGenerated, which defaults to true there.
func (r DuplicateResolution) MarshalJSON() ([]byte, error) {
	type plain DuplicateResolution
	m, err := mergeJSON(plain(r), map[string]bool{"deleteGenerated": !r.KeepGenerated})
	if err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

// DuplicatesQueued is what [Client.ResolveDuplicates] started.
type DuplicatesQueued struct {
	Groups int    `json:"queuedGroupCount"`
	JobID  string `json:"jobId"` // for [Client.WaitJob]; empty when nothing was queued
}

// ResolveDuplicates queues the groups for resolution in a background job.
// Removing a video removes the
// clips cut from it too.
func (c *Client) ResolveDuplicates(ctx context.Context, searchID string, r DuplicateResolution) (*DuplicatesQueued, error) {
	if searchID == "" || len(r.GroupIDs) == 0 {
		return nil, errors.New("cove: resolving needs a search id and groups")
	}
	if r.Action != "" && r.Action != ResolveRemove && r.Action != ResolveMerge {
		return nil, fmt.Errorf("cove: unknown resolution %q", r.Action)
	}
	switch r.FileHandling {
	case "", MergeRemove:
	case MergeAttach:
		if r.Action != ResolveMerge || r.DeleteFiles {
			return nil, errors.New(`cove: attaching files needs Action ResolveMerge and no DeleteFiles`)
		}
	default:
		return nil, fmt.Errorf("cove: unknown file handling %q", r.FileHandling)
	}
	return itemCall[DuplicatesQueued](ctx, c, http.MethodPost, "/api/videos/duplicate-searches/"+url.PathEscape(searchID)+"/resolve", r)
}
