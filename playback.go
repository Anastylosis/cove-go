package cove

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// PlaybackState is where a player stands.
type PlaybackState string

// Playback states. Cove counts a view or a completion only on the last two.
const (
	PlaybackActive    PlaybackState = "active"
	PlaybackPaused    PlaybackState = "paused"
	PlaybackEnded     PlaybackState = "ended"
	PlaybackAbandoned PlaybackState = "abandoned"
)

// PlaybackReport is what a player tells Cove about the user watching,
// listening to or reading one item. Only the first group matters to most
// callers. The rest belongs in every report: one without a field clears it on
// Cove's session.
type PlaybackReport struct {
	HostType Kind `json:"hostType"` // video, image, audio, text, segment or group
	HostID   int  `json:"hostId"`
	// MediaDurationSec cuts the intervals off at the end. When it is 0, and
	// was in the session's earlier reports, a video or audio is never
	// completed and its resume time stays at the end.
	MediaDurationSec float64 `json:"mediaDurationSec"`
	// PositionSec becomes the resume time of a video, audio or segment; nil
	// leaves it. PlaybackEnded at the end of a video or
	// audio resets it to 0.
	PositionSec *float64       `json:"currentPositionSec"`
	State       PlaybackState  `json:"state"`
	Intervals   []SpanInterval `json:"intervals"` // watched since the last report
	// SessionID is a UUID, a new one when empty. Cove groups reports into
	// sessions by itself, by the time between them.
	SessionID string `json:"sessionId"`

	// Where it played.
	Surface              string `json:"surface,omitempty"`
	ScopeKey             string `json:"scopeKey,omitempty"`
	Route                string `json:"route,omitempty"`
	Referrer             string `json:"referrer,omitempty"`
	RecommendationSource string `json:"recommendationSource,omitempty"`
	// What it played as part of.
	ParentHostType Kind `json:"parentHostType,omitempty"`
	ParentHostID   int  `json:"parentHostId,omitempty"`
	ItemHostType   Kind `json:"itemHostType,omitempty"`
	ItemHostID     int  `json:"itemHostId,omitempty"`
	GroupItemID    int  `json:"groupItemId,omitempty"`
	SegmentID      int  `json:"segmentId,omitempty"`
	// The part of the media played, for a segment or a range.
	ClipStartSec *float64 `json:"clipStartSec,omitempty"`
	ClipEndSec   *float64 `json:"clipEndSec,omitempty"`
	// How it played.
	Autoplay     *bool           `json:"autoplay,omitempty"`
	Muted        *bool           `json:"muted,omitempty"`
	Fullscreen   *bool           `json:"fullscreen,omitempty"`
	PlaybackRate float64         `json:"playbackRate,omitempty"`
	Context      json.RawMessage `json:"context,omitempty"` // any JSON of yours
}

// RecordPlayback adds to the user's history of an item, for [Client.History]
// and the resume time. It saves nothing, without an error, for a user who
// turned tracking off. To count a play without the watching use
// [Client.RecordPlay].
func (c *Client) RecordPlayback(ctx context.Context, r PlaybackReport) error {
	switch r.State {
	case PlaybackActive, PlaybackPaused, PlaybackEnded, PlaybackAbandoned:
	default: // Cove would take it for active
		return fmt.Errorf("cove: unknown playback state %q", r.State)
	}
	for _, i := range r.Intervals {
		if i.EndSec <= max(i.StartSec, 0) { // Cove would skip it
			return errors.New("cove: a playback interval ends before it starts, or before 0")
		}
	}
	if r.PositionSec != nil && *r.PositionSec < 0 {
		return errors.New("cove: a negative playback position; nil leaves the resume time")
	}
	if r.PositionSec == nil {
		r.PositionSec = new(-1.0) // Cove's way to leave it
	}
	if r.Intervals == nil {
		r.Intervals = []SpanInterval{}
	}
	if r.SessionID == "" {
		r.SessionID = newUUID()
	}
	return c.do(ctx, http.MethodPost, "/api/playback/intervals", r, nil)
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
