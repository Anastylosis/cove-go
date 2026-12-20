package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// VideoCreate is a new video. Empty fields are not sent; Organized always
// is, because Cove requires it. A video made this way has no file until one
// is assigned ([Client.AssignFile]); one with ParentVideoID is a sub-video,
// a clip of that video between ClipStartSec and ClipEndSec.
type VideoCreate struct {
	Title          string             `json:"title,omitempty"`
	Code           string             `json:"code,omitempty"`
	Details        string             `json:"details,omitempty"`
	Director       string             `json:"director,omitempty"`
	Date           string             `json:"date,omitempty"`           // YYYY, YYYY-MM or YYYY-MM-DD
	ProductionDate string             `json:"productionDate,omitempty"` // as Date
	Captions       string             `json:"captions,omitempty"`
	Rating         int                `json:"rating,omitempty"` // 1 to 100, per user
	Organized      bool               `json:"organized"`
	IsVR           bool               `json:"isVr,omitempty"`
	StudioID       int                `json:"studioId,omitempty"`
	ParentVideoID  int                `json:"parentVideoId,omitempty"`
	ClipStartSec   *float64           `json:"clipStartSec,omitempty"`
	ClipEndSec     *float64           `json:"clipEndSec,omitempty"`
	URLs           []string           `json:"urls,omitempty"`
	TagIDs         []int              `json:"tagIds,omitempty"`
	PerformerIDs   []int              `json:"performerIds,omitempty"`
	GalleryIDs     []int              `json:"galleryIds,omitempty"`
	Groups         []VideoGroupMember `json:"groups,omitempty"`
	RemoteIDs      []RemoteID         `json:"remoteIds,omitempty"`
	CustomFields   map[string]any     `json:"customFields,omitempty"`
}

// CreateVideo creates a video record and returns it.
func (c *Client) CreateVideo(ctx context.Context, v VideoCreate) (*Video, error) {
	var out Video
	if err := c.do(ctx, http.MethodPost, "/api/videos", v, &out); err != nil {
		return nil, err
	}
	out.scrub()
	return &out, nil
}

// CreateVideoFromFile imports the file at path, as Cove sees it, as a new
// video at once, without a scan, and returns it. A path Cove cannot see is a
// 400 [*HTTPError].
func (c *Client) CreateVideoFromFile(ctx context.Context, path string) (*Video, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("cove: importing a file needs its path")
	}
	var out Video
	if err := c.do(ctx, http.MethodPost, "/api/videos/from-file", map[string]string{"filePath": path}, &out); err != nil {
		return nil, err
	}
	out.scrub()
	return &out, nil
}

// VideoTotals is the size of a set of videos.
type VideoTotals struct {
	Count       int     `json:"count"`
	DurationSec float64 `json:"duration"`
	FileSize    int64   `json:"fileSize"` // bytes
}

// VideoTotals counts the videos matching f and adds up their length and
// size, without listing them.
func (c *Client) VideoTotals(ctx context.Context, f VideoFilter) (*VideoTotals, error) {
	var out VideoTotals
	q := filteredQuery[videoObjectFilter]{FindFilter: findFilter{Page: 1, PerPage: 1, Sort: "created_at", Direction: "asc"}, ObjectFilter: f.object()}
	if err := c.do(ctx, http.MethodPost, "/api/videos/aggregate", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FindVideoIDs returns the ids of every video matching f, in the stable order
// of [Client.FindVideos], in one request.
func (c *Client) FindVideoIDs(ctx context.Context, f VideoFilter) ([]int, error) {
	var out struct {
		IDs []int `json:"ids"`
	}
	q := filteredQuery[videoObjectFilter]{FindFilter: findFilter{Page: 1, PerPage: MaxPerPage, Sort: "created_at", Direction: "asc"}, ObjectFilter: f.object()}
	if err := c.do(ctx, http.MethodPost, "/api/videos/find-ids", q, &out); err != nil {
		return nil, err
	}
	return out.IDs, nil
}

// CoverComparison compares a video's cover with a candidate image.
type CoverComparison struct {
	// Verdict is "same", "upgrade" (the candidate is the same picture,
	// larger), "differs" or "unavailable" (one of them could not be read).
	Verdict   string      `json:"verdict"`
	Distance  *int        `json:"distance"` // perceptual distance
	Current   *CoverImage `json:"current"`
	Candidate *CoverImage `json:"candidate"`
}

// CoverImage is the size of an image in a [CoverComparison].
type CoverImage struct {
	Width    int `json:"width"`
	Height   int `json:"height"`
	ByteSize int `json:"byteSize"`
}

// CompareVideoCover has Cove fetch the image at imageURL and compare it with
// the video's cover, so a caller can tell whether a scraped cover is worth
// taking.
func (c *Client) CompareVideoCover(ctx context.Context, id int, imageURL string) (*CoverComparison, error) {
	var out CoverComparison
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/cover-comparison", id), map[string]string{"imageUrl": imageURL}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetVideoCoverFromFrame makes the frame at atSec (Cove's default point when
// nil) the video's cover. It replaces, and Cove deletes, any uploaded cover;
// a cover changed by someone else meanwhile gives [ErrConflict].
func (c *Client) SetVideoCoverFromFrame(ctx context.Context, id int, atSec *float64) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/cover/from-frame", id), map[string]*float64{"atSeconds": atSec}, nil)
}

// GenerateVideoScreenshot regenerates the video's generated thumbnail from
// the frame at atSec (Cove's default point when nil). An uploaded cover is
// left alone; the thumbnail shows where there is none.
func (c *Client) GenerateVideoScreenshot(ctx context.Context, id int, atSec *float64) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/generate-screenshot", id), map[string]*float64{"atSeconds": atSec}, nil)
}
