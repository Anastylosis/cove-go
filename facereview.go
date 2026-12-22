package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// UnlinkedFaces returns the faces linked to nobody, neither merged nor
// ignored, those with the most appearances first: 24 when limit is 0, at most
// 100. [Client.FindFaces] with Linked and Ignored false
// pages through all of them.
func (c *Client) UnlinkedFaces(ctx context.Context, limit int) ([]Face, error) {
	v := url.Values{}
	setID(v, "take", limit)
	return c.faceList(ctx, withQuery("/api/faces/review/unlinked", v))
}

// AIRunFaces returns the unlinked faces with a suggestion in the video or
// image that AI runs worked on between the two times, a minute of leeway
// included: 12 when limit is 0, at most 100. There are none when those runs
// found faces in more than one item.
func (c *Client) AIRunFaces(ctx context.Context, started, completed time.Time, limit int) ([]Face, error) {
	if started.IsZero() || completed.IsZero() {
		return nil, errors.New("cove: the faces of an AI run need both its times")
	}
	v := url.Values{"startedAt": {started.UTC().Format(time.RFC3339Nano)}, "completedAt": {completed.UTC().Format(time.RFC3339Nano)}}
	setID(v, "take", limit)
	return c.faceList(ctx, withQuery("/api/faces/review/ai-run", v))
}

// FaceReviewFilter narrows [Client.PerformerFaceReview].
type FaceReviewFilter struct {
	Query string // part of the label
	Path  string // in a file under this folder
}

// FaceReviewItem is a face that may be a performer's.
type FaceReviewItem struct {
	Face Face `json:"face"`
	// Distance to the performer's nearest face, for the visual and conflicts
	// categories: 0 for the same.
	Distance *float64 `json:"distance"`
	// Support is an extension's evidence, for the categories based on it.
	Support *FaceSupport `json:"support"`
}

// FaceSupport is the evidence that a face is the performer's.
type FaceSupport struct {
	Similarity float64 `json:"similarity"`
	// CompetingSimilarity is to the next best performer.
	CompetingSimilarity float64 `json:"competingSimilarity"`
	SupportingAssets    int     `json:"supportingAssets"`
	SharesMedia         bool    `json:"sharesMedia"` // with a file the performer is in
	Strong              bool    `json:"strong"`
}

// PerformerFaceReview returns one page (1-based, at most [MaxPerPage]) of the
// faces to review for a performer, best first (the rejected ones last changed
// first), and how many there are. Answer
// with [Client.LinkFaces].
func (c *Client) PerformerFaceReview(ctx context.Context, performerID int, category FaceReviewCategory, f FaceReviewFilter, pageNum, perPage int) ([]FaceReviewItem, int, error) {
	v := listPage(pageNum, perPage)
	setValues(v, map[string]string{"category": string(category), "q": f.Query, "path": f.Path})
	is, n, err := getPage[FaceReviewItem](ctx, c, fmt.Sprintf("/api/faces/review/performer/%d", performerID), v)
	for i := range is {
		is[i].Face.scrub()
	}
	return is, n, err
}

// HeldFace is a face linked to a performer that an extension did not merge
// into their main one by itself.
type HeldFace struct {
	Evidence     HeldFaceEvidence `json:"evidence"`
	CoverURL     *string          `json:"cover"`
	MainCoverURL *string          `json:"mainCover"`
}

// HeldFaceEvidence says why a [HeldFace] was held back.
type HeldFaceEvidence struct {
	FaceID          int    `json:"faceId"`
	MainFaceID      *int   `json:"mainFaceId"` // the face to merge into
	Reason          string `json:"reason"`
	SupportingFiles int    `json:"supportingFiles"`
}

// HeldFaces returns a performer's held faces. Without an extension that
// reviews them Cove answers 403: see [Client.FaceCapabilities].
func (c *Client) HeldFaces(ctx context.Context, performerID int) ([]HeldFace, error) {
	var out []HeldFace
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/faces/review/performer/%d/held", performerID), nil, &out)
	for i := range out {
		scrubImage(&out[i].CoverURL)
		scrubImage(&out[i].MainCoverURL)
	}
	return out, err
}

// MergeHeldFace merges a held face into the performer's main one. Faces that
// no longer pass the extension's checks give [ErrConflict].
func (c *Client) MergeHeldFace(ctx context.Context, performerID, mainFaceID, faceID int) error {
	return c.do(ctx, http.MethodPost, facePath(faceID, fmt.Sprintf("/review/performer/%d/merge-held/%d", performerID, mainFaceID)), nil, nil)
}

// FaceAssignment is a linked face that Cove doubts is its performer's, or an
// appearance of it.
type FaceAssignment struct {
	ID            int      `json:"id"`
	FaceID        int      `json:"faceId"`
	PerformerID   int      `json:"performerId"`
	PerformerName string   `json:"performerName"`
	HostType      Kind     `json:"hostType"` // where the doubtful appearance is
	HostID        int      `json:"hostId"`
	Seconds       *float64 `json:"seconds"`
	DetectionID   *int     `json:"detectionId"`
	// OwnDetectionID is of the performer, to compare.
	OwnDetectionID *int `json:"ownDetectionId"`
	// The performer it resembles more, if any.
	OtherPerformerID *int    `json:"otherPerformerId"`
	OtherName        *string `json:"otherName"`
	OtherDetectionID *int    `json:"otherDetectionId"`
	SupportingFiles  int     `json:"supportingFiles"`
	// Concern is "mixed" (several people) or "weakLink" when the whole face
	// is in doubt, and nil for a single appearance.
	Concern     *string            `json:"concern"`
	SampleCount int                `json:"sampleCount"`
	FileCount   int                `json:"fileCount"`
	Samples     []AssignmentSample `json:"samples"`
	// Version is what [Client.ReassignFace] checks.
	Version *string `json:"assignmentVersion"`
}

// AssignmentSample is one appearance of a [FaceAssignment]'s face.
type AssignmentSample struct {
	AppearanceID int      `json:"appearanceId"`
	DetectionID  *int     `json:"detectionId"`
	Similarity   float64  `json:"similarity"`
	HostType     Kind     `json:"hostType"`
	HostID       int      `json:"hostId"`
	Seconds      *float64 `json:"seconds"`
	Flagged      bool     `json:"flagged"` // the doubtful one
}

const maxAssignmentPage = 25

// FaceAssignments returns one page (1-based, at most 25) of the doubtful
// links of one performer, or of all with 0, the gravest first, and how many
// there are. You see each until you keep it. A page can hold fewer than the
// count promises. Without GroupSuggestions Cove answers 403, here and in the
// calls below: see [Client.FaceCapabilities].
func (c *Client) FaceAssignments(ctx context.Context, performerID, pageNum, perPage int) ([]FaceAssignment, int, error) {
	if perPage < 1 || perPage > maxAssignmentPage {
		perPage = maxAssignmentPage
	}
	v := listPage(pageNum, perPage)
	setID(v, "performerId", performerID)
	return getPage[FaceAssignment](ctx, c, "/api/faces/review/assignments", v)
}

// KeepFaceAssignment says that a doubtful link is right after all.
func (c *Client) KeepFaceAssignment(ctx context.Context, performerID, findingID int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/faces/review/performer/%d/assignments/%d/keep", performerID, findingID), nil, nil)
}

// MoveFaceAssignment moves the doubtful appearance of a [FaceAssignment] off
// its face, for the performer it resembles more. See
// [Client.MoveFaceAppearances]: only a new face is linked to that performer.
func (c *Client) MoveFaceAssignment(ctx context.Context, a FaceAssignment) ([]FaceMoved, error) {
	if a.OtherPerformerID == nil {
		return nil, errors.New("cove: the appearance resembles no other performer: use SeparateFaceAssignment")
	}
	var flagged []int
	if a.Concern != nil { // Cove picks it by itself only without a concern
		for _, s := range a.Samples {
			if s.Flagged {
				flagged = append(flagged, s.AppearanceID)
			}
		}
		if len(flagged) != 1 {
			return nil, fmt.Errorf("cove: %d flagged samples, want the one to move", len(flagged))
		}
	}
	return c.moveAssignment(ctx, a, flagged, false)
}

// SeparateFaceAssignment moves appearances of a [FaceAssignment] off its face:
// those of its Samples named by appearanceIDs, or without any the doubtful
// one, if there is no Concern. They go to a new, unlinked face, or to an
// existing one they match, whoever that is.
func (c *Client) SeparateFaceAssignment(ctx context.Context, a FaceAssignment, appearanceIDs []int) ([]FaceMoved, error) {
	if a.Concern != nil && len(appearanceIDs) == 0 {
		return nil, errors.New("cove: the whole face is in doubt: name the appearances to separate")
	}
	return c.moveAssignment(ctx, a, appearanceIDs, true)
}

func (c *Client) moveAssignment(ctx context.Context, a FaceAssignment, appearanceIDs []int, unlink bool) ([]FaceMoved, error) {
	if a.ID <= 0 || a.FaceID <= 0 {
		return nil, errNoAssignment
	}
	v := url.Values{"unlink": {strconv.FormatBool(unlink)}}
	for _, id := range appearanceIDs {
		v.Add("appearanceIds", strconv.Itoa(id))
	}
	return c.moveFaces(ctx, withQuery(facePath(a.FaceID, fmt.Sprintf("/assignments/%d/move", a.ID)), v), nil)
}

// ReassignFace links the whole face of a [FaceAssignment] that has a Concern
// to another performer. A face that changed since gives [ErrConflict].
func (c *Client) ReassignFace(ctx context.Context, a FaceAssignment, performerID int) (*Face, error) {
	if performerID <= 0 {
		return nil, errors.New("cove: reassigning a face needs a performer; UnassignFace removes the link")
	}
	return c.reassign(ctx, a, &performerID)
}

// UnassignFace unlinks the whole face of a [FaceAssignment], as
// [Client.ReassignFace] links it.
func (c *Client) UnassignFace(ctx context.Context, a FaceAssignment) (*Face, error) {
	return c.reassign(ctx, a, nil)
}

var errNoAssignment = errors.New("cove: this is not an assignment from FaceAssignments")

func (c *Client) reassign(ctx context.Context, a FaceAssignment, performerID *int) (*Face, error) {
	if a.ID <= 0 || a.FaceID <= 0 { // Cove would skip its check
		return nil, errNoAssignment
	}
	if a.Concern == nil || a.Version == nil {
		return nil, errors.New("cove: only the appearance is in doubt, not the face: use MoveFaceAssignment")
	}
	return c.faceCall(ctx, http.MethodPost, facePath(a.FaceID, "/link"),
		faceLink{PerformerID: performerID, FindingID: a.ID, Version: *a.Version})
}

// FaceImageSources says where a face's cover and detections were seen.
type FaceImageSources struct {
	Cover   FaceCover         `json:"cover"`
	Sources []FaceImageSource `json:"sources"`
}

// FaceCover is what is known about a face's stored cover.
type FaceCover struct {
	Stored      bool `json:"hasStoredCover"`
	DetectionID *int `json:"detectionId"` // what it shows; nil for an uploaded one
	// SourceOnFace is false when that detection has left the face.
	SourceOnFace bool `json:"sourceOnFace"`
}

// FaceImageSource is the place of one detection.
type FaceImageSource struct {
	DetectionID   int      `json:"detectionId"`
	HostType      Kind     `json:"hostType"` // KindVideo or KindImage
	HostID        int      `json:"hostId"`
	HostTitle     string   `json:"hostTitle"`
	ObservedAtSec *float64 `json:"observedAtSec"`
	SegmentID     *int     `json:"segmentId"` // the face's segment there
}

const maxImageSources = 50

// FaceImageSources returns the places of up to 50 of a face's detections, and
// of its cover's. A detection of another face is left out.
func (c *Client) FaceImageSources(ctx context.Context, id int, detectionIDs []int) (*FaceImageSources, error) {
	if len(detectionIDs) > maxImageSources {
		return nil, fmt.Errorf("cove: %d detections; Cove describes at most %d at once", len(detectionIDs), maxImageSources)
	}
	v := url.Values{}
	for _, d := range detectionIDs {
		v.Add("detectionIds", strconv.Itoa(d))
	}
	return itemCall[FaceImageSources](ctx, c, http.MethodGet, withQuery(facePath(id, "/image-sources"), v), nil)
}

// SetFaceCover cuts a face's cover out of one of its detections. Cove deletes
// the cover stored before for good. A frame it cannot read gives
// [ErrConflict].
func (c *Client) SetFaceCover(ctx context.Context, id, detectionID int) error {
	return c.do(ctx, http.MethodPost, facePath(id, "/cover/detection"), map[string]int{"detectionId": detectionID}, nil)
}
