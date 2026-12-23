package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
)

// VideoDeletion says what goes with a deleted video besides the record and
// **its sub-videos**, the clips cut from it ([Video.ChildVideoCount]), which
// always go too.
type VideoDeletion struct {
	// Files deletes the video's files from disk, shortly after Cove answers;
	// without it they stay and a later scan imports them again.
	Files bool `json:"deleteFiles,omitempty"`
	// Generated deletes what Cove generated for it (previews, sprites, …).
	Generated bool `json:"deleteGenerated,omitempty"`
}

// DeleteVideo deletes a video. This is the way to delete a video's last file
// ([Client.DeleteFiles] refuses a primary or only file). A missing id gives
// [ErrNotFound].
func (c *Client) DeleteVideo(ctx context.Context, id int, d VideoDeletion) error {
	q := url.Values{"deleteFile": {strconv.FormatBool(d.Files)}, "deleteGenerated": {strconv.FormatBool(d.Generated)}}
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/videos/%d?%s", id, q.Encode()), nil, nil)
}

// DeleteVideos deletes videos in a background job and returns its id; wait
// for it with [Client.WaitJob].
func (c *Client) DeleteVideos(ctx context.Context, ids []int, d VideoDeletion) (string, error) {
	if len(ids) == 0 {
		return "", errors.New("cove: deleting videos needs ids")
	}
	body, err := mergeJSON(map[string]any{"ids": ids}, d)
	if err != nil {
		return "", err
	}
	var out struct {
		JobID string `json:"jobId"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/videos/destroy", body, &out); err != nil {
		return "", err
	}
	return out.JobID, nil
}

// FileHandling says what a merge does with the files of the videos merged in.
type FileHandling string

// File handling modes.
const (
	// MergeAttach moves the sources' files onto the target.
	MergeAttach FileHandling = "attach"
	// MergeRemove drops the sources' files from the merged video, and with
	// them what is timed on them: generated segments always, and markers and
	// timed group items unless the files are equivalent (see
	// [MergeAssessment]). Without DeleteFiles a scan imports the files again.
	MergeRemove FileHandling = "remove"
)

// MergeOptions tunes [Client.MergeVideos].
type MergeOptions struct {
	// FileHandling is [MergeAttach] (the default) or [MergeRemove].
	FileHandling FileHandling
	// DeleteFiles deletes the sources' files from disk; only valid with
	// [MergeRemove]. Cove does it a few seconds after answering.
	DeleteFiles bool
	// KeepGenerated keeps the sources' generated files (thumbnails and such);
	// Cove deletes them by default. It matters with [MergeRemove] only.
	KeepGenerated bool
	// Metadata overrides how metadata is combined; nil keeps Cove's rules
	// (see [MergeMetadata]), which also merge play history.
	Metadata *MergeMetadata
}

// MergeMetadata overrides how a merge combines metadata; a non-nil list
// replaces the union, an empty one included. See
// docs/usage.md#deleting-merging-and-splitting-videos.
type MergeMetadata struct {
	// Fields picks, per scalar, whose value survives: "source" or "target".
	// Names: title, code, details, director, date, studioId, organized,
	// productionDate, isVr, captions, cover.
	Fields       map[string]string `json:"fields,omitempty"`
	TagIDs       []int             `json:"tagIds,omitzero"`
	PerformerIDs []int             `json:"performerIds,omitzero"`
	GalleryIDs   []int             `json:"galleryIds,omitzero"`
	URLs         []string          `json:"urls,omitzero"`
	RemoteIDs    []RemoteID        `json:"remoteIds,omitzero"`
	// CustomFields picks, per custom field, whose value survives, as Fields;
	// nil keeps Cove's combination.
	CustomFields map[string]string `json:"customFields,omitzero"`
}

type mergeFiles struct {
	Mode            FileHandling `json:"mode"`
	DeleteFiles     bool         `json:"deleteFiles"`
	DeleteGenerated bool         `json:"deleteGenerated"`
}

type mergeRequest struct {
	TargetID     int            `json:"targetId"`
	SourceIDs    []int          `json:"sourceIds"`
	Metadata     *MergeMetadata `json:"metadata,omitempty"`
	FileHandling mergeFiles     `json:"fileHandling"`
}

// MergeVideos merges the sources into the target, deleting them, and returns
// the merged video. It cannot be undone. A source that does not exist is
// skipped without an error.
func (c *Client) MergeVideos(ctx context.Context, targetID int, sourceIDs []int, o MergeOptions) (*Video, error) {
	if len(sourceIDs) == 0 {
		return nil, errors.New("cove: merge needs at least one source video")
	}
	if slices.Contains(sourceIDs, targetID) {
		return nil, errors.New("cove: a video cannot be merged into itself")
	}
	mode := o.FileHandling
	if mode == "" {
		mode = MergeAttach
	}
	if mode != MergeAttach && mode != MergeRemove {
		return nil, fmt.Errorf("cove: unknown merge file handling %q", mode)
	}
	if o.DeleteFiles && mode != MergeRemove {
		return nil, errors.New("cove: DeleteFiles needs FileHandling MergeRemove")
	}
	req := mergeRequest{
		TargetID: targetID, SourceIDs: sourceIDs, Metadata: o.Metadata,
		FileHandling: mergeFiles{mode, o.DeleteFiles, !o.KeepGenerated},
	}
	var v Video
	if err := c.do(ctx, http.MethodPost, "/api/videos/merge", req, &v); err != nil {
		return nil, err
	}
	v.scrub()
	return &v, nil
}

// MergeAssessment says how a source compares to the merge target.
type MergeAssessment struct {
	VideoID int `json:"videoId"`
	// FilesEquivalent is true when the source's files are the same media as
	// the target's.
	FilesEquivalent bool `json:"filesEquivalent"`
	// TimelineItemCount counts the source's segments, markers and timed group
	// items. Unless FilesEquivalent, a merge with [MergeRemove] loses them.
	TimelineItemCount int `json:"timelineItemCount"`
}

// AssessMerge compares each source to the target without changing anything.
func (c *Client) AssessMerge(ctx context.Context, targetID int, sourceIDs []int) ([]MergeAssessment, error) {
	if len(sourceIDs) == 0 {
		return nil, errors.New("cove: assess needs at least one source video")
	}
	var out []MergeAssessment
	body := map[string]any{"targetId": targetID, "sourceIds": sourceIDs}
	if err := c.do(ctx, http.MethodPost, "/api/videos/merge/assess", body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SetPrimaryFile makes fileID the file Cove plays for the video.
// expectedPrimaryFileID is the primary the caller last saw; if it changed
// meanwhile Cove answers 409 ([ErrConflict]) and nothing is changed.
func (c *Client) SetPrimaryFile(ctx context.Context, videoID, fileID, expectedPrimaryFileID int) error {
	if expectedPrimaryFileID <= 0 {
		return errors.New("cove: SetPrimaryFile needs the expected primary file id")
	}
	body := map[string]any{"fileId": fileID, "resolution": "direct", "expectedPrimaryFileId": expectedPrimaryFileID}
	var out struct {
		PrimaryFileID int `json:"primaryFileId"`
	}
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/alignments/apply", videoID), body, &out); err != nil {
		return err
	}
	if out.PrimaryFileID != 0 && out.PrimaryFileID != fileID {
		return fmt.Errorf("cove: video %d primary is file %d, wanted %d", videoID, out.PrimaryFileID, fileID)
	}
	return nil
}

// SplitOptions describe the video [Client.SplitFile] makes. A field left empty
// is copied from the video the file comes from.
type SplitOptions struct {
	Title    string `json:"title,omitempty"`
	Details  string `json:"details,omitempty"`
	Director string `json:"director,omitempty"`
	// Metadata, when set, describes the video whole instead: nothing is copied,
	// and the three above are ignored.
	Metadata *SplitMetadata `json:"metadata,omitempty"`
}

// SplitMetadata describes a video split off; what is left empty is empty.
type SplitMetadata struct {
	Title        string         `json:"title,omitempty"`
	Code         string         `json:"code,omitempty"`
	Details      string         `json:"details,omitempty"`
	Director     string         `json:"director,omitempty"`
	Date         string         `json:"date,omitempty"` // YYYY, YYYY-MM or YYYY-MM-DD
	IsVR         bool           `json:"isVr,omitempty"`
	StudioID     int            `json:"studioId,omitempty"`
	URLs         []string       `json:"urls,omitempty"`
	TagIDs       []int          `json:"tagIds,omitempty"`
	PerformerIDs []int          `json:"performerIds,omitempty"`
	GalleryIDs   []int          `json:"galleryIds,omitempty"`
	CustomFields map[string]any `json:"customFields,omitempty"`
}

// SplitFile moves a file of a multi-file video into a new video of its own
// and returns the new video's id.
func (c *Client) SplitFile(ctx context.Context, videoID, fileID int, o SplitOptions) (int, error) {
	body, err := mergeJSON(map[string]int{"fileId": fileID}, o)
	if err != nil {
		return 0, err
	}
	var out struct {
		VideoID int `json:"videoId"`
	}
	err = c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/split-file", videoID), body, &out)
	if err != nil {
		return 0, err
	}
	return out.VideoID, nil
}

// AssignFile attaches an existing file to the video, taking it from the video
// it was on. A file that is its video's primary or only file is a 409
// ([ErrConflict]); merge the videos instead.
func (c *Client) AssignFile(ctx context.Context, videoID, fileID int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/assign-file", videoID), map[string]any{"fileId": fileID}, nil)
}

// RescanVideo re-reads the video's primary file from disk and returns the job id.
// This is what refreshes sidecar captions and drops ones whose file moved.
func (c *Client) RescanVideo(ctx context.Context, id int) (string, error) {
	return c.startJob(ctx, fmt.Sprintf("/api/videos/%d/rescan", id), nil)
}
