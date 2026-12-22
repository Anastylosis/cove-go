package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Detection is a box around something seen in an image or a frame of a video.
type Detection struct {
	ID       int  `json:"id"`
	HostType Kind `json:"hostType"` // KindVideo or KindImage
	HostID   int  `json:"hostId"`
	// ObservedAtSec is the time in a video.
	ObservedAtSec *float64 `json:"observedAtSec"`
	FrameWidth    int      `json:"frameWidth"`
	FrameHeight   int      `json:"frameHeight"`
	Class         string   `json:"class"` // what it is, such as "face"
	Score         float64  `json:"score"`
	// The box, from its top left corner: in pixels of the frame, or as parts
	// of it when none is above 1.
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
	// Extra is the source's own JSON.
	Extra json.RawMessage `json:"extra"`
	// RefKind and RefID say who or what it is, such as "face" and a [Face].
	RefKind *string `json:"refKind"`
	RefID   *int64  `json:"refId"`
	// GroupKey joins the detections of one track.
	GroupKey    *string   `json:"groupKey"`
	SourceKey   string    `json:"sourceKey"` // "user" by hand
	SourceRunID *string   `json:"sourceRunId"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// DetectionDefinition is a detection to save, with the fields of [Detection].
// Empty fields after H are not sent.
type DetectionDefinition struct {
	ObservedAtSec *float64        `json:"observedAtSec,omitempty"`
	FrameWidth    int             `json:"frameWidth"`
	FrameHeight   int             `json:"frameHeight"`
	Class         string          `json:"class"`
	Score         float64         `json:"score"`
	X             float64         `json:"x"`
	Y             float64         `json:"y"`
	W             float64         `json:"w"`
	H             float64         `json:"h"`
	Extra         json.RawMessage `json:"extra,omitempty"`
	RefKind       string          `json:"refKind,omitempty"`
	RefID         int64           `json:"refId,omitempty"`
	GroupKey      string          `json:"groupKey,omitempty"`
	SourceKey     string          `json:"sourceKey,omitempty"` // "user" when empty
	SourceRunID   string          `json:"sourceRunId,omitempty"`
}

// Definition is the detection as [Client.UpdateDetection] takes it back.
func (d Detection) Definition() DetectionDefinition {
	return DetectionDefinition{
		ObservedAtSec: d.ObservedAtSec, FrameWidth: d.FrameWidth, FrameHeight: d.FrameHeight,
		Class: d.Class, Score: d.Score, X: d.X, Y: d.Y, W: d.W, H: d.H, Extra: d.Extra,
		RefKind: deref(d.RefKind), RefID: deref(d.RefID), GroupKey: deref(d.GroupKey),
		SourceKey: d.SourceKey, SourceRunID: deref(d.SourceRunID),
	}
}

func detectionsPath(host Kind, hostID int) (string, error) {
	if host != KindVideo && host != KindImage {
		return "", fmt.Errorf("cove: only videos and images have detections, not %q", host)
	}
	return fmt.Sprintf("/api/%s/%d/detections", host.plural(), hostID), nil
}

// Detections returns the detections in a video, by time, or in an image.
func (c *Client) Detections(ctx context.Context, host Kind, hostID int) ([]Detection, error) {
	path, err := detectionsPath(host, hostID)
	if err != nil {
		return nil, err
	}
	var out []Detection
	return out, c.do(ctx, http.MethodGet, path, nil, &out)
}

// GetDetection returns one detection of a video or image.
func (c *Client) GetDetection(ctx context.Context, host Kind, hostID, id int) (*Detection, error) {
	return c.detectionCall(ctx, http.MethodGet, host, hostID, id, nil)
}

// CreateDetection saves a detection in a video or image. Cove finds nothing
// by itself: this is how another program's findings get in.
func (c *Client) CreateDetection(ctx context.Context, host Kind, hostID int, d DetectionDefinition) (*Detection, error) {
	return c.detectionCall(ctx, http.MethodPost, host, hostID, 0, &d)
}

// UpdateDetection replaces a detection whole: start from
// [Detection.Definition].
func (c *Client) UpdateDetection(ctx context.Context, host Kind, hostID, id int, d DetectionDefinition) (*Detection, error) {
	if d.SourceKey == "" {
		d.SourceKey = "user" // an update has to say so
	}
	return c.detectionCall(ctx, http.MethodPut, host, hostID, id, &d)
}

func (c *Client) detectionCall(ctx context.Context, method string, host Kind, hostID, id int, d *DetectionDefinition) (*Detection, error) {
	path, err := detectionsPath(host, hostID)
	if err != nil {
		return nil, err
	}
	if method != http.MethodPost {
		path += fmt.Sprintf("/%d", id)
	}
	if d == nil {
		return itemCall[Detection](ctx, c, method, path, nil)
	}
	if strings.TrimSpace(d.Class) == "" {
		return nil, errors.New("cove: a detection needs a class")
	}
	return itemCall[Detection](ctx, c, method, path, d)
}

// DeleteDetection deletes a detection of a video or image.
func (c *Client) DeleteDetection(ctx context.Context, host Kind, hostID, id int) error {
	path, err := detectionsPath(host, hostID)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", path, id), nil, nil)
}

// ShotSet is the cuts found in one file of a video.
type ShotSet struct {
	ID            int        `json:"id"`
	FileID        int        `json:"fileId"`
	VideoID       *int       `json:"videoId"`
	IsPrimaryFile bool       `json:"isPrimaryFile"`
	SourceKey     string     `json:"sourceKey"`
	SourceRunID   *string    `json:"sourceRunId"`
	Model         *string    `json:"model"`
	ModelVersion  *string    `json:"modelVersion"`
	Mode          *string    `json:"mode"`
	DecodeBackend *string    `json:"decodeBackend"`
	FPS           *float64   `json:"fps"`
	FrameCount    *int       `json:"frameCount"`
	DurationSec   float64    `json:"durationSec"`
	ShotCount     int        `json:"shotCount"`
	Revision      int        `json:"revision"`
	EditedAt      *time.Time `json:"editedAt"`
	// IsStale is true when the file's size changed since.
	IsStale   bool            `json:"isStale"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
	Payload   json.RawMessage `json:"payload"`
	Shots     []Shot          `json:"shots"` // only from [Client.VideoShots]
}

// Shot is a stretch of a video between two cuts.
type Shot struct {
	StartSec     float64 `json:"startSec"`
	EndSec       float64 `json:"endSec"`
	StartFrame   *int    `json:"startFrame"`
	EndFrame     *int    `json:"endFrame"` // the first frame after it
	ShotType     *string `json:"shotType"`
	TransitionIn *string `json:"transitionIn"`
}

func shotsPath(videoID, fileID int) string {
	return withQuery(fmt.Sprintf("/api/videos/%d/shots", videoID), fileQuery(fileID))
}

// VideoShots returns the shots of a video's file, the primary one when fileID
// is 0; nil without an error when there are none. An extension finds them.
func (c *Client) VideoShots(ctx context.Context, videoID, fileID int) (*ShotSet, error) {
	var out *ShotSet
	return out, c.do(ctx, http.MethodGet, shotsPath(videoID, fileID), nil, &out)
}

// VideoShotSets returns the shot sets of all of a video's files, without the
// shots.
func (c *Client) VideoShotSets(ctx context.Context, videoID int) ([]ShotSet, error) {
	var out []ShotSet
	return out, c.do(ctx, http.MethodGet, fmt.Sprintf("/api/videos/%d/shots/sets", videoID), nil, &out)
}

// DeleteVideoShots deletes the shots of a video's file, the primary one when
// fileID is 0; [ErrNotFound] when there are none.
func (c *Client) DeleteVideoShots(ctx context.Context, videoID, fileID int) error {
	return c.do(ctx, http.MethodDelete, shotsPath(videoID, fileID), nil, nil)
}
