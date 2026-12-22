package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Face is one person's face, as gathered from the detections and appearances
// that belong to it. SetEntityImage, EntityImage and DeleteEntityImage take
// KindFace for its cover.
type Face struct {
	ID            int     `json:"id"`
	Label         *string `json:"label"`
	PerformerID   *int    `json:"performerId"` // who it is; nil when nobody said
	PerformerName *string `json:"performerName"`
	// CoverImageURL is in lists a crop of a detection when no cover is stored:
	// [Client.FaceImageSources] tells.
	CoverImageURL *string `json:"coverImageUrl"`
	Ignored       bool    `json:"ignored"`
	// MergedIntoFaceID is the face that took this one over.
	MergedIntoFaceID *int      `json:"mergedIntoFaceId"`
	DetectionCount   int       `json:"detectionCount"`
	VideoCount       int       `json:"videoCount"`
	ImageCount       int       `json:"imageCount"`
	PrimarySourceKey *string   `json:"primarySourceKey"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	AppearanceCount  int       `json:"appearanceCount"`
	FrameSampleCount int       `json:"frameSampleCount"`
	// TopSuggestion is who an extension thinks an unlinked face is.
	TopSuggestion *FaceMatch `json:"topSuggestion"`
	// The face is number PerformerFaceIndex of the PerformerFaceCount its
	// performer has; both are 0 where Cove does not work them out.
	PerformerFaceIndex int `json:"performerFaceIndex"`
	PerformerFaceCount int `json:"performerFaceCount"`
}

func (f *Face) scrub() {
	scrubImage(&f.CoverImageURL)
	if f.TopSuggestion != nil {
		scrubImage(&f.TopSuggestion.CoverImageURL)
	}
}

// Definition is the face as [Client.UpdateFace] takes it back.
func (f Face) Definition() FaceDefinition {
	return FaceDefinition{Label: deref(f.Label), PerformerID: f.PerformerID, Ignored: f.Ignored, PrimarySourceKey: deref(f.PrimarySourceKey)}
}

// FaceMatch is a performer suggested for a face.
type FaceMatch struct {
	// PerformerID is negative for somebody only the extension knows.
	PerformerID   int     `json:"performerId"`
	PerformerName string  `json:"performerName"`
	CoverImageURL *string `json:"coverImageUrl"`
	Confidence    float64 `json:"confidence"` // 0 to 100, unlike any Similarity
	// LocalPerformerID is the performer in the library, when there is one.
	LocalPerformerID       *int    `json:"localPerformerId"`
	ExternalURL            *string `json:"externalUrl"`
	LocalPerformerHasImage bool    `json:"localPerformerHasImage"`
	// LocalPerformerIsLocalOnly says that no metadata server knows them.
	LocalPerformerIsLocalOnly bool `json:"localPerformerIsLocalOnly"`
}

// FaceDefinition is a face to save, whole.
type FaceDefinition struct {
	Label            string `json:"label,omitempty"`
	PerformerID      *int   `json:"performerId,omitempty"`
	Ignored          bool   `json:"ignored"`
	PrimarySourceKey string `json:"primarySourceKey,omitempty"`
}

// FaceFilter selects faces; the set fields must all match. A merged face is
// never found, only the one that took it over.
type FaceFilter struct {
	LabelIncludes string // a substring of the label, case-insensitively
	// PathIncludes is a substring of the path of a file with a recorded
	// appearance; a detection alone is not one.
	PathIncludes  string
	PerformerIDs  []int // linked to any of these performers
	Linked        *bool // linked to a performer at all
	Ignored       *bool
	HasSuggestion *bool
	// Criteria passes any of Cove's face criteria as they are, merged in
	// last, as for [VideoFilter.Criteria].
	Criteria map[string]any
}

func (f FaceFilter) object() map[string]any {
	o := itemFilter{path: f.PathIncludes, performers: f.PerformerIDs}.object()
	if f.LabelIncludes != "" {
		o["labelCriterion"] = stringCriterion{Value: f.LabelIncludes, Modifier: "includes"}
	}
	for k, v := range map[string]*bool{"linkedCriterion": f.Linked, "ignoredCriterion": f.Ignored, "hasSuggestionCriterion": f.HasSuggestion} {
		if v != nil {
			o[k] = map[string]bool{"value": *v}
		}
	}
	for k, v := range f.Criteria {
		o[k] = v
	}
	return o
}

// FindFaces returns one page of the faces matching f, oldest first, and how
// many match. Pages are 1-based and hold at most [MaxPerPage].
func (c *Client) FindFaces(ctx context.Context, f FaceFilter, pageNum, perPage int) ([]Face, int, error) {
	fs, n, err := findItems[Face](ctx, c, KindFace, f.object(), pageNum, perPage)
	return scrubFaces(fs), n, err
}

// FindAllFaces returns every face matching f, oldest first. On an error the
// pages already read are returned with it.
func (c *Client) FindAllFaces(ctx context.Context, f FaceFilter) ([]Face, error) {
	return findAllPages(func(pageNum int) ([]Face, int, error) {
		return c.FindFaces(ctx, f, pageNum, MaxPerPage)
	})
}

func scrubFaces(fs []Face) []Face {
	for i := range fs {
		fs[i].scrub()
	}
	return fs
}

func (c *Client) faceCall(ctx context.Context, method, path string, body any) (*Face, error) {
	f, err := itemCall[Face](ctx, c, method, path, body)
	if err != nil {
		return nil, err
	}
	f.scrub()
	return f, nil
}

func (c *Client) faceList(ctx context.Context, path string) ([]Face, error) {
	var out []Face
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	return scrubFaces(out), err
}

func facePath(id int, rest string) string { return itemPath(KindFace, id) + rest }

// GetFace returns one face, a merged one included.
func (c *Client) GetFace(ctx context.Context, id int) (*Face, error) {
	return c.faceCall(ctx, http.MethodGet, facePath(id, ""), nil)
}

// CreateFace saves a face. Detections join it through their RefKind "face"
// and RefID.
func (c *Client) CreateFace(ctx context.Context, f FaceDefinition) (*Face, error) {
	return c.faceCall(ctx, http.MethodPost, "/api/faces", f)
}

// UpdateFace replaces all of a face's fields, **so a definition without a
// PerformerID unlinks it**: start from [Face.Definition].
func (c *Client) UpdateFace(ctx context.Context, id int, f FaceDefinition) (*Face, error) {
	return c.faceCall(ctx, http.MethodPut, facePath(id, ""), f)
}

// FaceDeleteImpact is what goes when a face is deleted.
type FaceDeleteImpact struct {
	DetectionCount int  `json:"detectionCount"`
	EmbeddingCount int  `json:"embeddingCount"`
	SegmentCount   int  `json:"segmentCount"`
	HasCoverImage  bool `json:"hasCoverImage"`
	// ReleasedMergedFaceCount counts the faces merged into this one, which
	// become faces of their own again.
	ReleasedMergedFaceCount int `json:"releasedMergedFaceCount"`
}

// FaceDeleteImpact tells what deleting a face would take along.
func (c *Client) FaceDeleteImpact(ctx context.Context, id int) (*FaceDeleteImpact, error) {
	return itemCall[FaceDeleteImpact](ctx, c, http.MethodGet, facePath(id, "/delete-impact"), nil)
}

// DeleteFace deletes a face with what [Client.FaceDeleteImpact] counts, and
// takes its performer off the videos and images where only its recorded
// appearances had put them. For a face with detections alone, call
// [Client.UnlinkFace] first: else they stay.
func (c *Client) DeleteFace(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, facePath(id, ""), nil, nil)
}

// DeleteFaces deletes the faces as [Client.DeleteFace] does, in a background
// job, and returns its id; wait for it with [Client.WaitJob].
func (c *Client) DeleteFaces(ctx context.Context, ids []int) (string, error) {
	if len(ids) == 0 {
		return "", errors.New("cove: bulk delete needs ids")
	}
	return c.startJob(ctx, "/api/faces/batch/delete", map[string]any{"faceIds": ids})
}

// IgnoreFace marks a face as one not to bother with, or takes the mark off.
func (c *Client) IgnoreFace(ctx context.Context, id int, ignored bool) (*Face, error) {
	return c.faceCall(ctx, http.MethodPost, facePath(id, "/ignore"), map[string]bool{"ignored": ignored})
}

// LinkFace says that a face is the performer's, in place of anybody it was
// linked to. Cove puts the performer on the videos and images it appears in
// at that moment; a detection added later does not. With setImage the face becomes the performer's image, if they have none and
// no remote id.
func (c *Client) LinkFace(ctx context.Context, id, performerID int, setImage bool) (*Face, error) {
	if performerID <= 0 {
		return nil, errors.New("cove: linking a face needs a performer; UnlinkFace removes the link")
	}
	return c.faceCall(ctx, http.MethodPost, facePath(id, "/link"), faceLink{PerformerID: &performerID, SetPerformerImage: setImage})
}

// UnlinkFace takes a face from its performer.
func (c *Client) UnlinkFace(ctx context.Context, id int) (*Face, error) {
	return c.faceCall(ctx, http.MethodPost, facePath(id, "/link"), faceLink{})
}

type faceLink struct {
	PerformerID       *int   `json:"performerId"`
	SetPerformerImage bool   `json:"setPerformerImage,omitempty"`
	FindingID         int    `json:"assignmentFindingId,omitempty"`
	Version           string `json:"assignmentVersion,omitempty"`
}

// CreatePerformerFromFace creates a performer and links an unlinked face to
// them; with setImage the face becomes their image. A name already taken
// gives [ErrConflict].
func (c *Client) CreatePerformerFromFace(ctx context.Context, id int, name string, setImage bool) (*Face, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("cove: a performer needs a name")
	}
	return c.faceCall(ctx, http.MethodPost, facePath(id, "/create-performer"),
		map[string]any{"name": name, "setPerformerImage": setImage})
}

// MergeFace merges the source into the target face and returns the target.
// Cove keeps the source but no longer lists it. The target takes over its performer
// and label when it has none of its own; otherwise the source's performer goes
// from the videos and images only it had put them on.
func (c *Client) MergeFace(ctx context.Context, targetID, sourceID int) (*Face, error) {
	if err := c.do(ctx, http.MethodPost, facePath(sourceID, "/merge-into"), map[string]int{"targetFaceId": targetID}, nil); err != nil {
		return nil, err
	}
	f, err := c.GetFace(ctx, targetID)
	if err != nil {
		return nil, fmt.Errorf("cove: merged, but could not read the target face: %w", err)
	}
	return f, nil
}

// MergedFace is a face that was merged into another.
type MergedFace struct {
	ID       int        `json:"id"`
	Label    *string    `json:"label"`
	MergedAt *time.Time `json:"mergedAt"`
	Cause    *string    `json:"cause"` // in words
	CanUndo  bool       `json:"canUndo"`
}

// MergedFaces returns the faces merged into a face.
func (c *Client) MergedFaces(ctx context.Context, id int) ([]MergedFace, error) {
	var out []MergedFace
	return out, c.do(ctx, http.MethodGet, facePath(id, "/merged-faces"), nil, &out)
}

// UndoFaceMerge makes a merged face one of its own again; id is the merged
// face, not the one that took it over, which keeps a label it took.
func (c *Client) UndoFaceMerge(ctx context.Context, id int) (*Face, error) {
	return c.faceCall(ctx, http.MethodPost, facePath(id, "/undo-merge"), nil)
}

// FaceAppearance is a face's presence in one video or image.
type FaceAppearance struct {
	AppearanceID               int      `json:"appearanceId"`
	HostType                   Kind     `json:"hostType"` // KindVideo or KindImage
	HostID                     int      `json:"hostId"`
	Title                      string   `json:"title"`
	ThumbnailURL               string   `json:"thumbnailUrl"`
	FrameSampleCount           int      `json:"frameSampleCount"`
	RetainedSpatialSampleCount int      `json:"retainedSpatialSampleCount"`
	SegmentCount               int      `json:"segmentCount"`
	FirstSeenAtSec             *float64 `json:"firstSeenAtSec"`
	LastSeenAtSec              *float64 `json:"lastSeenAtSec"`
	TopConfidence              *float64 `json:"topConfidence"`
}

// FaceAppearances returns one page (1-based, at most [MaxPerPage]) of where a
// face appears, by title, and how many there are. For a face without recorded
// appearances Cove makes them up from its detections, and those are not what
// [Client.FacesIn] reads.
func (c *Client) FaceAppearances(ctx context.Context, id, pageNum, perPage int) ([]FaceAppearance, int, error) {
	v := listPage(pageNum, perPage)
	v.Set("sort", "title")
	as, n, err := getPage[FaceAppearance](ctx, c, facePath(id, "/appearances"), v)
	for i := range as {
		as[i].ThumbnailURL = stripAccessToken(as[i].ThumbnailURL)
	}
	return as, n, err
}

func listPage(pageNum, perPage int) url.Values {
	if perPage < 1 || perPage > MaxPerPage {
		perPage = MaxPerPage
	}
	return url.Values{"page": {strconv.Itoa(max(pageNum, 1))}, "perPage": {strconv.Itoa(perPage)}}
}

// FaceDetections returns the detections of a face and of those merged into
// it, last changed first.
func (c *Client) FaceDetections(ctx context.Context, id int) ([]Detection, error) {
	var out []Detection
	return out, c.do(ctx, http.MethodGet, facePath(id, "/detections"), nil, &out)
}

// HostFace is a face with its appearance in one video or image.
type HostFace struct {
	ID               int      `json:"id"`
	Label            *string  `json:"label"`
	PerformerID      *int     `json:"performerId"`
	PerformerName    *string  `json:"performerName"`
	CoverImageURL    *string  `json:"coverImageUrl"`
	AppearanceCount  int      `json:"appearanceCount"` // everywhere, as the three below
	FrameSampleCount int      `json:"frameSampleCount"`
	VideoCount       int      `json:"videoCount"`
	ImageCount       int      `json:"imageCount"`
	FirstSeenAtSec   *float64 `json:"firstSeenAtSec"`
	LastSeenAtSec    *float64 `json:"lastSeenAtSec"`
	TopConfidence    *float64 `json:"topConfidence"`
	// HostTrackCount counts its tracks here: see [Client.FaceTracks].
	HostTrackCount int `json:"hostTrackCount"`
}

// FacesIn returns the faces with a recorded appearance in a video or image,
// which extensions make: a detection alone is not one. A missing video or
// image has none, without an error.
func (c *Client) FacesIn(ctx context.Context, host Kind, hostID int) ([]HostFace, error) {
	if err := checkFaceHost(host, hostID); err != nil {
		return nil, err
	}
	var out []HostFace
	err := c.do(ctx, http.MethodGet, itemPath(host, hostID)+"/faces", nil, &out)
	for i := range out {
		scrubImage(&out[i].CoverImageURL)
	}
	return out, err
}

func checkFaceHost(host Kind, hostID int) error {
	if (host != KindVideo && host != KindImage) || hostID <= 0 {
		return fmt.Errorf("cove: faces appear in a video or an image, not in %q %d", host, hostID)
	}
	return nil
}

// PerformerFaces returns the faces linked to a performer, those with the most
// appearances first; a missing performer has none.
func (c *Client) PerformerFaces(ctx context.Context, performerID int) ([]Face, error) {
	return c.faceList(ctx, itemPath(KindPerformer, performerID)+"/faces")
}

// SimilarFace is a face that looks like another.
type SimilarFace struct {
	ID               int       `json:"id"`
	Label            *string   `json:"label"`
	PerformerID      *int      `json:"performerId"`
	PerformerName    *string   `json:"performerName"`
	CoverImageURL    *string   `json:"coverImageUrl"`
	Ignored          bool      `json:"ignored"`
	MergedIntoFaceID *int      `json:"mergedIntoFaceId"` // always nil
	DetectionCount   int       `json:"detectionCount"`
	VideoCount       int       `json:"videoCount"`
	ImageCount       int       `json:"imageCount"`
	PrimarySourceKey *string   `json:"primarySourceKey"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	AppearanceCount  int       `json:"appearanceCount"`
	FrameSampleCount int       `json:"frameSampleCount"`
	// Distance is 0 for the same direction and up to 2 for the opposite.
	Distance float64 `json:"distance"`
	// Rejected says that you turned it down for the face's performer.
	Rejected bool `json:"rejectedForSourcePerformer"`
	// The embeddings compared, with OtherPerformer true.
	SourceSamples *int `json:"sourceSamples"`
	MatchSamples  *int `json:"matchSamples"`
}

// SimilarFaceFilter narrows [Client.SimilarFaces]; set fields must all match.
type SimilarFaceFilter struct {
	Query      string // part of the label or the performer's name
	Path       string // in a file under this folder
	KindFamily string // of the embeddings to compare
	Linked     *bool  // linked to a performer
	// OtherPerformer false drops faces linked to somebody else than this one
	// is. True keeps only those, leaves out ignored ones, and returns the
	// nearest face of each performer; the filters then come before Candidates.
	OtherPerformer *bool
	Rejected       *bool // as [SimilarFace.Rejected]
	// Candidates is how many of the nearest faces are looked at before the
	// filters: 80 when 0, at most 250.
	Candidates int
}

// SimilarFaces returns one page (1-based, at most [MaxPerPage]) of the faces
// nearest to one, nearest first, and how many there are, never more than
// Candidates. Cove compares
// embeddings, so there is none for a face without; nor is a missing face an
// error.
func (c *Client) SimilarFaces(ctx context.Context, id int, f SimilarFaceFilter, pageNum, perPage int) ([]SimilarFace, int, error) {
	v := listPage(pageNum, perPage)
	setValues(v, map[string]string{"q": f.Query, "path": f.Path, "kindFamily": f.KindFamily})
	setID(v, "k", f.Candidates)
	for k, b := range map[string]*bool{"linked": f.Linked, "otherPerformer": f.OtherPerformer, "markedNotPerformer": f.Rejected} {
		if b != nil {
			v.Set(k, strconv.FormatBool(*b))
		}
	}
	fs, n, err := getPage[SimilarFace](ctx, c, facePath(id, "/similar"), v)
	for i := range fs {
		scrubImage(&fs[i].CoverImageURL)
	}
	return fs, n, err
}

// FaceCapabilities is what the installed extensions can do with faces for
// your account: the last two also need the right to edit faces and to see
// every video, image, performer and embedding.
type FaceCapabilities struct {
	// EditOccurrences is needed by FaceTracks, SplitFace, FaceNotPresent and
	// MoveFaceAppearances.
	EditOccurrences bool `json:"canEditOccurrences"`
	Suggest         bool `json:"canSuggest"`
	// GroupSuggestions is needed by the assignment review, and for a
	// [FaceReviewItem] to have Support.
	GroupSuggestions bool `json:"canGroupSuggestions"`
	ReviewHeldFaces  bool `json:"canReviewHeldFaces"`
}

// FaceCapabilities tells what face extensions offer you: without any, nothing.
func (c *Client) FaceCapabilities(ctx context.Context) (*FaceCapabilities, error) {
	return itemCall[FaceCapabilities](ctx, c, http.MethodGet, "/api/faces/capabilities", nil)
}

// FaceSuggestion is a [FaceMatch] with the reasons for it.
type FaceSuggestion struct {
	FaceMatch
	Why      string         `json:"why"`
	Evidence []FaceEvidence `json:"evidence"`
	// ConflictGroupID joins suggestions that compete for the face.
	ConflictGroupID *string `json:"conflictGroupId"`
	// The metadata server a reference match comes from, its id there, and
	// whether accepting it refreshes the performer from that server.
	ReferenceEndpoint                *string `json:"referenceEndpoint"`
	ReferenceExternalID              *string `json:"referenceExternalId"`
	ReferenceWillRefreshFromMetadata bool    `json:"referenceWillRefreshFromMetadata"`
}

// FaceEvidence is a known face that a suggestion rests on.
type FaceEvidence struct {
	FaceID       int     `json:"faceId"`
	ThumbnailURL *string `json:"thumbnailUrl"`
	Similarity   float64 `json:"similarity"`
}

// FaceSuggestions returns who an unlinked face may be, likeliest first; maxResults
// 0 leaves the number to Cove. It needs an extension that suggests.
func (c *Client) FaceSuggestions(ctx context.Context, id, maxResults int) ([]FaceSuggestion, error) {
	v := url.Values{}
	setID(v, "maxResults", maxResults)
	var out []FaceSuggestion
	err := c.do(ctx, http.MethodGet, withQuery(facePath(id, "/suggestions"), v), nil, &out)
	for i := range out {
		scrubImage(&out[i].CoverImageURL)
		for j := range out[i].Evidence {
			scrubImage(&out[i].Evidence[j].ThumbnailURL)
		}
	}
	return out, err
}

// FaceVerdict is the answer to a [FaceSuggestion].
type FaceVerdict string

// The verdicts Cove knows.
const (
	FaceAccept FaceVerdict = "accept" // link the face to the performer
	// FaceReject stops suggesting them: to you, or to everybody when their
	// PerformerID is negative. It does not undo a link.
	FaceReject FaceVerdict = "reject"
	FaceMerge  FaceVerdict = "merge" // accept, and merge SecondaryPerformerIDs in
)

// FaceDecision answers a suggestion. Only merging needs one to be there: a
// performer nobody suggested can be accepted and rejected too.
type FaceDecision struct {
	PerformerID int         `json:"performerId"` // of the [FaceMatch], so it may be negative
	Verdict     FaceVerdict `json:"decision"`
	// SetPerformerImage is as for [Client.LinkFace].
	SetPerformerImage     bool  `json:"setPerformerImage,omitempty"`
	SecondaryPerformerIDs []int `json:"secondaryPerformerIds,omitempty"`
	// Pass the suggestion's to keep the metadata server's id with the
	// performer, and to refresh them from there.
	ReferenceEndpoint       string `json:"referenceEndpoint,omitempty"`
	ReferenceExternalID     string `json:"referenceExternalId,omitempty"`
	ReferenceUpdateMetadata bool   `json:"referenceUpdateMetadata,omitempty"`
}

// DecideFaceSuggestion records your answer to a suggestion. It needs an
// account: Cove answers 401 when it runs with none.
func (c *Client) DecideFaceSuggestion(ctx context.Context, id int, d FaceDecision) (*Face, error) {
	return c.faceCall(ctx, http.MethodPost, facePath(id, "/suggestions/decision"), d)
}

// FaceSkipped is a face a batch left as it was.
type FaceSkipped struct {
	FaceID int    `json:"faceId"`
	Reason string `json:"reason"`
}

// FaceFailed is a face a batch could not change.
type FaceFailed struct {
	FaceID int    `json:"faceId"`
	Error  string `json:"error"`
}

// FaceTopLinks says which faces to link to their first suggestion.
type FaceTopLinks struct {
	FaceIDs []int `json:"faceIds"`
	// CreateFromReference creates a performer for a face whose suggestions are
	// all missing from the library; without it such faces are skipped.
	CreateFromReference bool `json:"createFromReference,omitempty"`
	// LinkConflicting takes the first of competing suggestions, and
	// MergeConflicting with it merges the others into that performer.
	// Without it such faces are skipped. It can create a performer even
	// without CreateFromReference.
	LinkConflicting  bool `json:"linkConflicting,omitempty"`
	MergeConflicting bool `json:"mergeConflicting,omitempty"`
}

// FaceTopLinkResult is what became of each face: a skipped or failed one is
// no error.
type FaceTopLinkResult struct {
	Succeeded []int         `json:"succeeded"`
	Skipped   []FaceSkipped `json:"skipped"`
	Failed    []FaceFailed  `json:"failed"`
}

// LinkTopSuggestions links each face to the first suggested performer that is
// in the library, **which can be a far weaker match than the first one**,
// [Face].TopSuggestion. It links ignored faces too. The call is not held to
// the HTTP client's timeout.
func (c *Client) LinkTopSuggestions(ctx context.Context, l FaceTopLinks) (*FaceTopLinkResult, error) {
	if len(l.FaceIDs) == 0 {
		return nil, errors.New("cove: linking faces needs their ids")
	}
	if l.MergeConflicting && !l.LinkConflicting {
		return nil, errors.New("cove: MergeConflicting does nothing without LinkConflicting")
	}
	return itemCall[FaceTopLinkResult](context.WithValue(ctx, noTimeout{}, true), c, http.MethodPost, "/api/faces/batch/link-top-suggestion", l)
}

// FaceReviewCategory is a group of unlinked faces to review for a performer.
type FaceReviewCategory string

// All but FaceReviewVisual and FaceReviewRejected need an extension that
// suggests. Without GroupSuggestions in [FaceCapabilities], FaceReviewReady and
// the finer groups are empty and FaceReviewUnsure holds everything.
const (
	FaceReviewSuggested FaceReviewCategory = "suggested" // all suggested as the performer
	FaceReviewReady     FaceReviewCategory = "ready"     // of those, with strong evidence from other files
	FaceReviewUnsure    FaceReviewCategory = "review"    // the rest of those
	FaceReviewConflicts FaceReviewCategory = "conflicts" // suggested as somebody else, but much alike
	FaceReviewVisual    FaceReviewCategory = "visual"    // alike, with no suggestion
	FaceReviewRejected  FaceReviewCategory = "rejected"  // those you rejected for the performer
	// Finer groups of FaceReviewSuggested, by their evidence.
	FaceReviewSupported FaceReviewCategory = "supported" // strong, sharing no file with the performer
	FaceReviewShared    FaceReviewCategory = "shared"    // strong, but sharing one
	FaceReviewLimited   FaceReviewCategory = "limited"   // weak
)

// FaceLinks says which faces are a performer's and which are not.
type FaceLinks struct {
	PerformerID int   `json:"performerId"`
	FaceIDs     []int `json:"faceIds"` // to link, unless you rejected them before
	RejectIDs   []int `json:"rejectFaceIds,omitempty"`
	// OverrideIDs are linked although you rejected them. Cove refuses them
	// with the Category ready, supported, shared or limited.
	OverrideIDs []int `json:"overrideRejectFaceIds,omitempty"`
	// Category is where a review found them: Cove then skips those whose
	// suggestion changed since. It does not look for conflicts and rejected.
	Category FaceReviewCategory `json:"reviewCategory,omitempty"`
}

// FaceLinkResult is what became of each face: a skipped or failed one is no
// error.
type FaceLinkResult struct {
	Linked   []int         `json:"linked"`
	Rejected []int         `json:"rejected"`
	Skipped  []FaceSkipped `json:"skipped"`
	Failed   []FaceFailed  `json:"failed"`
}

// LinkFaces links faces to one performer and records those that are not
// theirs, for you alone. Unlike [Client.LinkFace] it skips a face that is
// already linked, and an ignored one. The call is not held to the HTTP
// client's timeout.
func (c *Client) LinkFaces(ctx context.Context, l FaceLinks) (*FaceLinkResult, error) {
	if len(l.FaceIDs)+len(l.RejectIDs)+len(l.OverrideIDs) == 0 {
		return nil, errors.New("cove: linking faces needs their ids")
	}
	if l.FaceIDs == nil {
		l.FaceIDs = []int{}
	}
	return itemCall[FaceLinkResult](context.WithValue(ctx, noTimeout{}, true), c, http.MethodPost, "/api/faces/batch/link", l)
}

// FaceTrack is one continuous appearance of a face in a video or image.
type FaceTrack struct {
	GroupKey                  string   `json:"groupKey"`
	FirstSeenSec              *float64 `json:"firstSeenSeconds"`
	LastSeenSec               *float64 `json:"lastSeenSeconds"`
	SampleCount               int      `json:"sampleCount"`
	DetectionCount            int      `json:"detectionCount"`
	RepresentativeFrameSec    *float64 `json:"representativeFrameSeconds"`
	TopConfidence             *float64 `json:"topConfidence"`
	RepresentativeDetectionID *int     `json:"representativeDetectionId"`
	// SuggestedGroup is the same for tracks that look like one person.
	SuggestedGroup int `json:"suggestedGroup"`
}

// FaceTracks returns a face's tracks in one video or image, to split it by.
// Like the calls below it needs an extension that edits occurrences, and
// gives [errors.ErrUnsupported] without: see [Client.FaceCapabilities].
func (c *Client) FaceTracks(ctx context.Context, id int, host Kind, hostID int) ([]FaceTrack, error) {
	if err := checkFaceHost(host, hostID); err != nil {
		return nil, err
	}
	v := url.Values{"hostType": {string(host)}}
	setID(v, "hostId", hostID)
	var out []FaceTrack
	return out, c.do(ctx, http.MethodGet, withQuery(facePath(id, "/host-tracks"), v), nil, &out)
}

// FaceSplit is what splitting a face moved, and where to.
type FaceSplit struct {
	FaceFound              bool `json:"faceFound"` // these four are always true, true, true, false
	HostHadFace            bool `json:"hostHadFace"`
	GroupKeysMatched       bool `json:"groupKeysMatched"`
	WouldEmptyFace         bool `json:"wouldEmptyFace"`
	MovedAppearanceCount   int  `json:"movedAppearanceCount"`
	MovedDetectionCount    int  `json:"movedDetectionCount"`
	MovedSegmentCount      int  `json:"movedSegmentCount"`
	MovedEmbeddingCount    int  `json:"movedEmbeddingCount"`
	TargetFaceID           int  `json:"targetFaceId"`
	CreatedNewFace         bool `json:"createdNewFace"`
	MergedIntoExistingFace bool `json:"mergedIntoExistingFace"`
}

// SplitFace moves some of a face's tracks in one video or image to another
// face, an existing one they match or a new one. Moving all of them is
// refused: that is [Client.FaceNotPresent]. Like the two calls below, it
// deletes the face's cover when the detection that shows leaves, and is not
// held to the HTTP client's timeout.
func (c *Client) SplitFace(ctx context.Context, id int, host Kind, hostID int, groupKeys []string) (*FaceSplit, error) {
	if err := checkFaceHost(host, hostID); err != nil {
		return nil, err
	}
	if len(groupKeys) == 0 {
		return nil, errors.New("cove: splitting a face needs the tracks to move")
	}
	return itemCall[FaceSplit](context.WithValue(ctx, noTimeout{}, true), c, http.MethodPost, facePath(id, "/split"),
		FaceMove{HostType: host, HostID: hostID, GroupKeys: groupKeys})
}

// FaceRemoval is what became of a face's occurrences where it is not.
type FaceRemoval struct {
	FaceFound         bool `json:"faceFound"` // always true, as is HostHadFace
	HostHadFace       bool `json:"hostHadFace"`
	MovedHostCount    int  `json:"movedHostCount"`
	TargetFaceID      *int `json:"targetFaceId"`
	CreatedNewFace    bool `json:"createdNewFace"`
	MergedIntoTarget  bool `json:"mergedIntoTarget"`
	SourceFaceEmptied bool `json:"sourceFaceEmptied"`
}

// FaceNotPresent says that a face is not in the video or image after all. Its
// occurrences there go to the right face, with any elsewhere that clearly
// match them.
func (c *Client) FaceNotPresent(ctx context.Context, id int, host Kind, hostID int) (*FaceRemoval, error) {
	if err := checkFaceHost(host, hostID); err != nil {
		return nil, err
	}
	return itemCall[FaceRemoval](context.WithValue(ctx, noTimeout{}, true), c, http.MethodPost, facePath(id, "/not-present"), FaceMove{HostType: host, HostID: hostID})
}

// FaceMove names what to move off a face in one video or image: the tracks
// with these keys, or Everything it has there.
type FaceMove struct {
	HostType  Kind     `json:"hostType"`
	HostID    int      `json:"hostId"`
	GroupKeys []string `json:"groupKeys,omitempty"`
	// Everything has to be set when GroupKeys is empty, and only then.
	Everything bool `json:"-"`
}

// FaceMoved is what became of one [FaceMove].
type FaceMoved struct {
	HostType            Kind    `json:"hostType"`
	HostID              int     `json:"hostId"`
	TargetFaceID        *int    `json:"targetFaceId"`
	CreatedNewFace      bool    `json:"createdNewFace"`
	AlreadyMoved        bool    `json:"alreadyMoved"` // the face was not there
	LinkedPerformerName *string `json:"linkedPerformerName"`
	Error               *string `json:"error"`
}

type faceMoves struct {
	Moves       []FaceMove `json:"moves"`
	PerformerID int        `json:"performerId,omitempty"`
}

// MoveFaceAppearances moves appearances off a face, in any number of videos
// and images. With a performerID the new faces this makes are linked to that
// performer and merged into one; 0 leaves them unlinked. **An existing face
// that takes some keeps its own performer or none**: check CreatedNewFace.
// AlreadyMoved is no error. When some of it failed the error says so, and the
// outcomes are returned with it. The call is not held to the HTTP client's
// timeout.
func (c *Client) MoveFaceAppearances(ctx context.Context, id int, moves []FaceMove, performerID int) ([]FaceMoved, error) {
	if len(moves) == 0 {
		return nil, errors.New("cove: moving appearances needs a video or image")
	}
	for _, m := range moves {
		if err := checkFaceHost(m.HostType, m.HostID); err != nil {
			return nil, err
		}
		if (len(m.GroupKeys) == 0) != m.Everything {
			return nil, errors.New("cove: a face move needs either GroupKeys or Everything")
		}
	}
	return c.moveFaces(ctx, facePath(id, "/move-appearances"), faceMoves{moves, performerID})
}

func (c *Client) moveFaces(ctx context.Context, path string, body any) ([]FaceMoved, error) {
	var out struct {
		Outcomes []FaceMoved `json:"outcomes"`
	}
	if err := c.do(context.WithValue(ctx, noTimeout{}, true), http.MethodPost, path, body, &out); err != nil {
		return nil, err
	}
	var errs []error
	for _, o := range out.Outcomes {
		if o.Error != nil {
			errs = append(errs, fmt.Errorf("cove: face appearances in %s %d: %s", o.HostType, o.HostID, *o.Error))
		}
	}
	return out.Outcomes, errors.Join(errs...)
}
