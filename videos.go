package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	mrand "math/rand/v2"
	"net/http"
	"strings"
	"time"
)

// Video is a Cove video. One from a list has TagIDs but no Tags and no
// fingerprints; one from [Client.GetVideo] has both but no TagIDs.
type Video struct {
	ID            int            `json:"id"`
	Title         *string        `json:"title"`
	Code          *string        `json:"code"`
	Date          *string        `json:"date"`
	Details       *string        `json:"details"`
	Director      *string        `json:"director"`
	Organized     bool           `json:"organized"`
	StudioID      *int           `json:"studioId"`
	StudioName    *string        `json:"studioName"`
	URLs          []string       `json:"urls"`
	Tags          []Tag          `json:"tags"`
	TagIDs        []int          `json:"tagIds"`
	Performers    []PerformerRef `json:"performers"`
	RemoteIDs     []RemoteID     `json:"remoteIds"`
	Files         []VideoFile    `json:"files"`
	PrimaryFileID *int           `json:"primaryFileId"`
	// ImagePath is relative to the server root, with Cove's access_token
	// parameter removed.
	ImagePath *string `json:"imagePath"`

	ProductionDate *string        `json:"productionDate"`
	Captions       *string        `json:"captions"`
	IsVR           bool           `json:"isVr"`
	VR             *VideoVR       `json:"vr"` // nil: Cove detects the layout
	Groups         []GroupRef     `json:"groups"`
	Galleries      []GalleryRef   `json:"galleries"`
	CustomFields   map[string]any `json:"customFields"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
	// ParentVideoID is set on a sub-video, a clip Cove cut from another
	// video, together with its place in the parent.
	ParentVideoID    *int     `json:"parentVideoId"`
	ParentVideoTitle *string  `json:"parentVideoTitle"`
	ClipStartSec     *float64 `json:"clipStartSec"`
	ClipEndSec       *float64 `json:"clipEndSec"`
	ChildVideoCount  int      `json:"childVideoCount"`
	ImportWarnings   []string `json:"importWarnings"`
	// OpenHealthIssueCount counts the file health issues open on the video.
	OpenHealthIssueCount int `json:"openHealthIssueCount"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Lists leave it out.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

// GroupRef is a group as embedded in a video, with the video's place in it.
type GroupRef struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	VideoIndex int    `json:"videoIndex"`
}

// GalleryRef is a gallery as embedded in a video.
type GalleryRef struct {
	ID    int     `json:"id"`
	Title *string `json:"title"`
	Date  *string `json:"date"`
}

// PerformerRef is a performer as embedded in a video.
type PerformerRef struct {
	ID             int     `json:"id"`
	Name           string  `json:"name"`
	Disambiguation *string `json:"disambiguation"`
}

// RemoteID links a video to an entry on a metadata server such as StashDB;
// it is Cove's counterpart of Stash's stash_ids.
type RemoteID struct {
	Endpoint string `json:"endpoint"`
	RemoteID string `json:"remoteId"`
}

// VideoFile is a media file attached to a video. A video from a list carries
// no fingerprints or captions; [Client.GetVideo] fills both.
type VideoFile struct {
	ID       int    `json:"id"`
	Path     string `json:"path"`
	Basename string `json:"basename"`
	Format   string `json:"format"`
	Size     int64  `json:"size"`
	// Duration is in seconds, BitRate in bits per second.
	Duration     float64       `json:"duration"`
	Width        int           `json:"width"`
	Height       int           `json:"height"`
	VideoCodec   string        `json:"videoCodec"`
	AudioCodec   string        `json:"audioCodec"`
	FrameRate    float64       `json:"frameRate"`
	BitRate      int64         `json:"bitRate"`
	Fingerprints []Fingerprint `json:"fingerprints"`
	Captions     []Caption     `json:"captions"`
	// SourceUnreadableReason is set when Cove could not read the file.
	SourceUnreadableReason *string `json:"sourceUnreadableReason"`
}

// Caption is a subtitle track Cove attached to a file, from a sidecar next to
// it. It is per file, not per video.
type Caption struct {
	ID           int    `json:"id"`
	LanguageCode string `json:"languageCode"`
	CaptionType  string `json:"captionType"`
	Filename     string `json:"filename"`
}

// Fingerprint is a file hash; Type is "oshash", "md5" or "phash".
type Fingerprint struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// Fingerprint returns the value of the given type, or "".
func (f VideoFile) Fingerprint(typ string) string {
	for _, fp := range f.Fingerprints {
		if fp.Type == typ {
			return fp.Value
		}
	}
	return ""
}

// PrimaryFile returns the file Cove plays, or nil for a video without files.
func (v *Video) PrimaryFile() *VideoFile {
	if v.PrimaryFileID != nil {
		for i := range v.Files {
			if v.Files[i].ID == *v.PrimaryFileID {
				return &v.Files[i]
			}
		}
	}
	if len(v.Files) > 0 {
		return &v.Files[0]
	}
	return nil
}

// HasRemoteID reports whether the video is linked to any metadata server.
func (v *Video) HasRemoteID() bool { return len(v.RemoteIDs) > 0 }

// TagNames returns the names of the video's tags. List results carry only
// TagIDs, so names come from lookup ([Client.TagNames]); an ID missing from
// it is skipped.
func (v *Video) TagNames(lookup map[int]string) []string {
	if len(v.Tags) > 0 {
		out := make([]string, len(v.Tags))
		for i, t := range v.Tags {
			out[i] = t.Name
		}
		return out
	}
	out := make([]string, 0, len(v.TagIDs))
	for _, id := range v.TagIDs {
		if name, ok := lookup[id]; ok {
			out = append(out, name)
		}
	}
	return out
}

func (v *Video) scrub() {
	if v.ImagePath != nil {
		s := stripAccessToken(*v.ImagePath)
		v.ImagePath = &s
	}
}

// VideoFilter narrows [Client.FindVideos]. Zero fields do not filter,
// and neither does an empty list.
type VideoFilter struct {
	// PathIncludes matches a substring of any file path, case-insensitively.
	PathIncludes string
	// PerformerIDs matches videos with any of these performers.
	PerformerIDs []int
	// StudioIDs matches videos from any of these studios.
	StudioIDs []int
	// HasRemoteID keeps only linked (true) or unlinked (false) videos.
	HasRemoteID *bool
	// UpdatedAfter keeps videos Cove changed after this time. Moving,
	// splitting and assigning files does not count as a change, so it cannot
	// drive a sync of the file layout.
	UpdatedAfter time.Time
	// Criteria passes any of Cove's video criteria as they are, keyed by
	// Cove's name ("ratingCriterion", …), merged in last, so a key here
	// replaces a field above. See docs/usage.md#any-criterion.
	Criteria map[string]any
}

type stringCriterion struct {
	Value    string `json:"value"`
	Modifier string `json:"modifier"`
}

type intCriterion struct {
	Value    int    `json:"value"`
	Modifier string `json:"modifier"`
}

type multiIDCriterion struct {
	Value    []int  `json:"value"`
	Modifier string `json:"modifier"`
}

type fingerprintCriterion struct {
	Type     string `json:"type"`
	Value    string `json:"value"`
	Modifier string `json:"modifier"`
}

type videoObjectFilter struct {
	PathCriterion          *stringCriterion      `json:"pathCriterion,omitempty"`
	FingerprintCriterion   *fingerprintCriterion `json:"fingerprintCriterion,omitempty"`
	PerformersCriterion    *multiIDCriterion     `json:"performersCriterion,omitempty"`
	StudiosCriterion       *multiIDCriterion     `json:"studiosCriterion,omitempty"`
	RemoteIDCountCriterion *intCriterion         `json:"remoteIdCountCriterion,omitempty"`
	UpdatedAtCriterion     *stringCriterion      `json:"updatedAtCriterion,omitempty"`
	extra                  map[string]any
}

func (o videoObjectFilter) MarshalJSON() ([]byte, error) {
	type plain videoObjectFilter
	b, err := json.Marshal(plain(o))
	if err != nil || len(o.extra) == 0 {
		return b, err
	}
	m := map[string]any{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	for k, v := range o.extra {
		m[k] = v
	}
	return json.Marshal(m)
}

func (f VideoFilter) object() videoObjectFilter {
	o := videoObjectFilter{extra: f.Criteria}
	if f.PathIncludes != "" {
		o.PathCriterion = &stringCriterion{Value: f.PathIncludes, Modifier: "includes"}
	}
	if len(f.PerformerIDs) > 0 {
		o.PerformersCriterion = &multiIDCriterion{Value: f.PerformerIDs, Modifier: "includes"}
	}
	if len(f.StudioIDs) > 0 {
		o.StudiosCriterion = &multiIDCriterion{Value: f.StudioIDs, Modifier: "includes"}
	}
	if f.HasRemoteID != nil {
		mod := "equals"
		if *f.HasRemoteID {
			mod = "greaterThan"
		}
		o.RemoteIDCountCriterion = &intCriterion{Value: 0, Modifier: mod}
	}
	if !f.UpdatedAfter.IsZero() {
		o.UpdatedAtCriterion = &stringCriterion{Value: f.UpdatedAfter.UTC().Format(time.RFC3339), Modifier: "greaterThan"}
	}
	return o
}

// Cove's default order is updated_at, which shifts under a run that writes;
// created_at (ties broken by id) does not.
type findFilter struct {
	Query     string `json:"q,omitempty"`
	Page      int    `json:"page"`
	PerPage   int    `json:"perPage"`
	Sort      string `json:"sort"`
	Direction string `json:"direction"`
	Seed      int    `json:"seed,omitempty"`
}

type filteredQuery[F any] struct {
	FindFilter   findFilter `json:"findFilter"`
	ObjectFilter F          `json:"objectFilter"`
}

type page[T any] struct {
	TotalCount int `json:"totalCount"`
	Items      []T `json:"items"`
}

// MaxPerPage is the page size this client asks for. Cove's GET lists cap
// pages at 1000; its POST finds do not, but large pages are slow to build.
const MaxPerPage = 1000

// GetVideo returns one video by id; a missing id gives [ErrNotFound].
func (c *Client) GetVideo(ctx context.Context, id int) (*Video, error) {
	var v Video
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/videos/%d", id), nil, &v); err != nil {
		return nil, err
	}
	v.scrub()
	return &v, nil
}

// FindVideos returns one page of videos
// plus the total count, oldest first unless o says otherwise.
func (c *Client) FindVideos(ctx context.Context, f VideoFilter, o ListOptions) ([]Video, int, error) {
	return c.findVideoPage(ctx, f.object(), o)
}

// FindAllVideos returns every video matching f. progress, if non-nil, is
// called after each page. On an error, including cancellation, the pages
// already read are returned with it.
func (c *Client) FindAllVideos(ctx context.Context, f VideoFilter, progress func(done, total int)) ([]Video, error) {
	return c.findAllVideos(ctx, f.object(), progress)
}

// FindVideoByPath returns the video owning the file at path, as Cove sees it.
// No match gives [ErrNotFound]; a token that cannot read paths, [ErrNoFilePaths].
func (c *Client) FindVideoByPath(ctx context.Context, path string) (*Video, error) {
	vs, err := c.findAllVideos(ctx, videoObjectFilter{
		PathCriterion: &stringCriterion{Value: path, Modifier: "equals"},
	}, nil)
	if err != nil {
		return nil, err
	}
	blank := 0
	for i := range vs {
		for _, f := range vs[i].Files {
			if f.Path == path {
				return &vs[i], nil
			}
			if f.Path == "" {
				blank++
			}
		}
	}
	if blank > 0 {
		return nil, ErrNoFilePaths
	}
	return nil, ErrNotFound
}

// FindVideosByFingerprint returns every video with a file matching the hash.
// Cove keeps byte-identical files as separate videos, so expect more than one.
func (c *Client) FindVideosByFingerprint(ctx context.Context, typ, value string) ([]Video, error) {
	// Cove drops a criterion with a blank type, which would match everything.
	if strings.TrimSpace(typ) == "" || strings.TrimSpace(value) == "" {
		return nil, errors.New("cove: fingerprint lookup needs a type and a value")
	}
	return c.findAllVideos(ctx, videoObjectFilter{
		FingerprintCriterion: &fingerprintCriterion{Type: typ, Value: value, Modifier: "equals"},
	}, nil)
}

func (c *Client) findVideoPage(ctx context.Context, f videoObjectFilter, o ListOptions) ([]Video, int, error) {
	find, err := o.find(entityList)
	if err != nil {
		return nil, 0, err
	}
	var p page[Video]
	q := filteredQuery[videoObjectFilter]{FindFilter: find, ObjectFilter: f}
	// Cove keeps this answer for a second, whatever was rated or played since.
	// The seed, unused by any order but random, makes each request its own.
	if find.Sort != "random" {
		q.FindFilter.Seed = 1 + mrand.IntN(math.MaxInt32)
	}
	if err := c.do(ctx, http.MethodPost, "/api/videos/find", q, &p); err != nil {
		return nil, 0, err
	}
	for i := range p.Items {
		p.Items[i].scrub()
	}
	return p.Items, p.TotalCount, nil
}

func (c *Client) findAllVideos(ctx context.Context, o videoObjectFilter, progress func(done, total int)) ([]Video, error) {
	var out []Video
	for pageNum := 1; ; pageNum++ {
		items, total, err := c.findVideoPage(ctx, o, ListOptions{Page: pageNum})
		if err != nil {
			return out, err
		}
		out = append(out, items...)
		if progress != nil {
			progress(len(out), total)
		}
		if len(items) == 0 || len(out) >= total {
			return out, nil
		}
	}
}

// foldEqual is how Cove compares names for uniqueness.
func foldEqual(a, b string) bool { return strings.EqualFold(a, b) }
