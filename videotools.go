package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// TimeRange is a part of a video's timeline, in seconds.
type TimeRange struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// CutPreview is what cutting parts out of a video's primary file would do.
type CutPreview struct {
	FileID         int     `json:"fileId"`
	SourceDuration float64 `json:"sourceDuration"`
	Exact          bool    `json:"exact"`
	// Kept is where the kept parts really start and end: a lossless cut
	// moves each start back to a keyframe.
	Kept           []TimeRange `json:"kept"`
	OutputDuration float64     `json:"outputDuration"`
	RemovedSeconds float64     `json:"removedSeconds"`
	SourceBytes    int64       `json:"sourceBytes"`
	EstimatedBytes int64       `json:"estimatedBytes"`
	Items          []CutItem   `json:"items"`
}

// CutItem is what a cut does to one timed item (a marker, segment or clip):
// Outcome is kept, moved, joined or removed.
type CutItem struct {
	Kind     string   `json:"kind"`
	ID       int      `json:"id"`
	Title    *string  `json:"title"`
	Start    float64  `json:"start"`
	End      *float64 `json:"end"`
	Outcome  string   `json:"outcome"`
	NewStart *float64 `json:"newStart"`
	NewEnd   *float64 `json:"newEnd"`
}

// PreviewCut returns what removing these ranges from the video would do,
// changing nothing. exact previews a re-encoding cut, which lands on the
// marks; otherwise a lossless one.
func (c *Client) PreviewCut(ctx context.Context, videoID int, exact bool, remove ...TimeRange) (*CutPreview, error) {
	if len(remove) == 0 {
		return nil, errors.New("cove: a cut needs ranges to remove")
	}
	var p CutPreview
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/cut/preview", videoID),
		map[string]any{"remove": remove, "exact": exact}, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// VideoCut is the cuts for one video. FileID is the primary file the times
// were read against ([CutPreview.FileID]); Cove skips a video whose primary
// has changed since.
type VideoCut struct {
	VideoID int         `json:"videoId"`
	FileID  int         `json:"fileId"`
	Remove  []TimeRange `json:"remove"`
}

// EncodeOptions say how a cut or a conversion writes its files. Empty
// fields keep Cove's defaults.
type EncodeOptions struct {
	// Codec is h264, hevc or av1, or copy to keep the stream (the default
	// for a cut, which then cannot land exactly; hevc for a conversion).
	Codec string `json:"codec,omitempty"`
	// Container is mp4 or mkv; a cut also takes source, its default.
	Container string `json:"container,omitempty"`
	// Effort is highSoftware, highHardware (the default), balancedSoftware
	// or balancedHardware.
	Effort string `json:"effort,omitempty"`
	// OutputFrameRate re-encodes at a lower frame rate, 1 to 240.
	OutputFrameRate float64 `json:"outputFrameRate,omitempty"`
	// ReplaceOriginal makes the new file the video's primary, moves what is
	// timed on it along, and deletes the original from disk.
	ReplaceOriginal bool `json:"replaceOriginal,omitempty"`
}

// ConversionStart is a started conversion or cut job.
type ConversionStart struct {
	JobID     string `json:"jobId"`
	ItemCount int    `json:"itemCount"`
}

// CutVideos cuts the videos in a background job.
func (c *Client) CutVideos(ctx context.Context, cuts []VideoCut, o EncodeOptions) (*ConversionStart, error) {
	if len(cuts) == 0 {
		return nil, errors.New("cove: cutting needs videos")
	}
	body, err := mergeJSON(o, map[string]any{"videos": cuts})
	if err != nil {
		return nil, err
	}
	var s ConversionStart
	if err := c.do(ctx, http.MethodPost, "/api/videos/cut", body, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// ConversionOptions are a conversion's [EncodeOptions] and when to convert.
type ConversionOptions struct {
	EncodeOptions
	// ConvertMarginalSavings converts when the predicted saving is small.
	ConvertMarginalSavings bool `json:"convertMarginalSavings,omitempty"`
	// ConvertEvenIfLarger converts when the result is predicted larger.
	ConvertEvenIfLarger bool `json:"convertEvenIfLarger,omitempty"`
}

// ConvertVideos re-encodes the videos' primary files in a background job.
func (c *Client) ConvertVideos(ctx context.Context, videoIDs []int, o ConversionOptions) (*ConversionStart, error) {
	if len(videoIDs) == 0 {
		return nil, errors.New("cove: converting needs videos")
	}
	if o.OutputFrameRate != 0 && (o.OutputFrameRate < 1 || o.OutputFrameRate > 240) {
		return nil, errors.New("cove: an output frame rate is 1 to 240")
	}
	body, err := mergeJSON(o, map[string]any{"videoIds": videoIDs})
	if err != nil {
		return nil, err
	}
	var s ConversionStart
	if err := c.do(ctx, http.MethodPost, "/api/video-conversion", body, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Encoder is the encoder Cove would use for a codec on its machine.
type Encoder struct {
	Codec    string  `json:"codec"`
	Encoder  *string `json:"encoder"` // nil when none works
	Hardware bool    `json:"hardware"`
}

// Encoders returns the encoder each codec would use. The first call after
// Cove starts runs short test encodes and takes a while.
func (c *Client) Encoders(ctx context.Context) ([]Encoder, error) {
	var out []Encoder
	return out, c.do(ctx, http.MethodGet, "/api/video-conversion/encoders", nil, &out)
}

// AlignmentFiles is a video's files as the primary-file change sees them.
type AlignmentFiles struct {
	PrimaryFileID *int            `json:"primaryFileId"`
	Files         []AlignmentFile `json:"files"`
}

// AlignmentFile is one file of [AlignmentFiles].
type AlignmentFile struct {
	ID       int     `json:"id"`
	Basename string  `json:"basename"`
	Duration float64 `json:"duration"`
	// Available is false when the file is missing on disk.
	Available bool `json:"available"`
}

// VideoAlignmentFiles returns the video's files and its primary.
func (c *Client) VideoAlignmentFiles(ctx context.Context, videoID int) (*AlignmentFiles, error) {
	var f AlignmentFiles
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/videos/%d/alignments", videoID), nil, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// PrimaryFileAssessment says whether another file can become a video's
// primary without moving what is timed on it.
type PrimaryFileAssessment struct {
	SourceFileID   *int     `json:"sourceFileId"` // the current primary
	TargetFileID   int      `json:"targetFileId"`
	SourceDuration *float64 `json:"sourceDuration"`
	TargetDuration float64  `json:"targetDuration"`
	// Equivalent is true when the timeline carries over as it is.
	Equivalent bool `json:"equivalent"`
	// Match is identical, timeline, fingerprints, unverified, misaligned or
	// different.
	Match string `json:"match"`
	// CanAlign is true when both files are on disk to look for an alignment.
	CanAlign bool `json:"canAlign"`
	// DependencyCounts counts the timed items (segments, clips, …) by kind.
	DependencyCounts map[string]int `json:"dependencyCounts"`
	DependencyCount  int            `json:"dependencyCount"`
}

// AssessPrimaryFile compares fileID with the video's primary file.
func (c *Client) AssessPrimaryFile(ctx context.Context, videoID, fileID int) (*PrimaryFileAssessment, error) {
	var a PrimaryFileAssessment
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/alignments/assess", videoID),
		map[string]int{"sourceFileId": 0, "targetFileId": fileID}, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// AlignmentAnchor maps a time on one file to the same footage on another,
// within a Section of footage the two share.
type AlignmentAnchor struct {
	SourceSec float64 `json:"sourceSec"`
	TargetSec float64 `json:"targetSec"`
	Section   int     `json:"section"`
}

// AlignmentProposal is what [Client.FindAlignment] found.
type AlignmentProposal struct {
	Anchors    []AlignmentAnchor `json:"anchors"` // empty: none found
	SampleStep float64           `json:"sampleStep"`
	Message    string            `json:"message"`
}

// FindAlignment samples both files of the video and proposes anchors
// between them. Both must be on disk; it reads frames and can take a while.
func (c *Client) FindAlignment(ctx context.Context, videoID, sourceFileID, targetFileID int) (*AlignmentProposal, error) {
	var p AlignmentProposal
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/alignments/analyze", videoID),
		map[string]int{"sourceFileId": sourceFileID, "targetFileId": targetFileID}, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// AlignmentReview is a set of anchors to preview between two files.
type AlignmentReview struct {
	SourceFileID   int               `json:"sourceFileId"`
	TargetFileID   int               `json:"targetFileId"`
	SourceDuration float64           `json:"sourceDuration"`
	TargetDuration float64           `json:"targetDuration"`
	Anchors        []AlignmentAnchor `json:"anchors"`
}

// AlignmentPreview is where the anchors would move each timed item.
type AlignmentPreview struct {
	Items []AlignedItem `json:"dependencies"`
	// Comparisons pair a frame of each file for a few segments and clips.
	Comparisons      []AlignmentComparison `json:"comparisons"`
	ComparisonCounts map[string]int        `json:"comparisonCounts"`
	Message          string                `json:"message"`
}

// AlignedItem is a timed item and where the anchors put it.
type AlignedItem struct {
	Kind     string   `json:"kind"`
	ID       int      `json:"id"`
	Title    *string  `json:"title"`
	StartSec float64  `json:"startSec"`
	EndSec   *float64 `json:"endSec"`
	// Mapped is nil when the anchors do not cover the item.
	Mapped *AlignedRange `json:"mapped"`
}

// AlignedRange is where an item lands on the target file, in seconds.
type AlignedRange struct {
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
}

// AlignmentComparison is a frame of each file at an item's aligned times.
// The thumbnails are what Cove's frame extractor returns, nil when a frame
// could not be read.
type AlignmentComparison struct {
	Kind            string  `json:"kind"`
	ID              int     `json:"id"`
	Title           *string `json:"title"`
	SourceSec       float64 `json:"sourceSec"`
	TargetSec       float64 `json:"targetSec"`
	SourceThumbnail *string `json:"sourceThumbnail"`
	TargetThumbnail *string `json:"targetThumbnail"`
}

// PreviewAlignment returns where the anchors would move what is timed on
// the video, changing nothing.
func (c *Client) PreviewAlignment(ctx context.Context, videoID int, r AlignmentReview) (*AlignmentPreview, error) {
	if len(r.Anchors) == 0 {
		return nil, errors.New("cove: an alignment needs anchors")
	}
	var p AlignmentPreview
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/alignments/preview", videoID), r, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// TimedRef names a timed item of a video, as in [AlignmentPreview].
type TimedRef struct {
	Kind string `json:"kind"`
	ID   int    `json:"id"`
}

// PrimaryFileResolution is what happens to what is timed on the old primary
// file; see [PrimaryFileChange].
type PrimaryFileResolution string

// Primary file resolutions.
const (
	PrimaryDirect PrimaryFileResolution = "direct"
	PrimaryAlign  PrimaryFileResolution = "align"
	PrimaryDelete PrimaryFileResolution = "delete"
)

// PrimaryFileChange makes another file a video's primary. Resolution says
// what happens to the timed items: "direct" keeps them (Cove refuses when
// the files are not equivalent and items exist), "align" moves them by
// Anchors, "delete" deletes them all. Delete names items to delete anyway.
type PrimaryFileChange struct {
	FileID int `json:"fileId"`
	// ExpectedPrimaryFileID is the primary the caller last saw; a change
	// since gives [ErrConflict].
	ExpectedPrimaryFileID int                   `json:"expectedPrimaryFileId"`
	Resolution            PrimaryFileResolution `json:"resolution"`
	Anchors               []AlignmentAnchor     `json:"anchors,omitempty"`
	Delete                []TimedRef            `json:"deleteDependencies,omitempty"`
}

// PrimaryFileChanged counts what a change of primary file did to the timed
// items.
type PrimaryFileChanged struct {
	Mapped int `json:"mapped"`
	// Deleted counts the items named in Delete too when they do not exist.
	Deleted int `json:"deleted"`
}

// ChangePrimaryFile applies ch.
func (c *Client) ChangePrimaryFile(ctx context.Context, videoID int, ch PrimaryFileChange) (*PrimaryFileChanged, error) {
	switch {
	case ch.FileID <= 0 || ch.ExpectedPrimaryFileID <= 0:
		return nil, errors.New("cove: a primary file change needs the file and the expected primary")
	case ch.Resolution != PrimaryDirect && ch.Resolution != PrimaryAlign && ch.Resolution != PrimaryDelete:
		return nil, fmt.Errorf("cove: unknown resolution %q", ch.Resolution)
	case ch.Resolution == PrimaryAlign && len(ch.Anchors) == 0:
		return nil, errors.New("cove: aligning needs anchors")
	}
	return itemCall[PrimaryFileChanged](ctx, c, http.MethodPost, fmt.Sprintf("/api/videos/%d/alignments/apply", videoID), ch)
}
