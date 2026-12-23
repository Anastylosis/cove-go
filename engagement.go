package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Kind names a kind of entity, for the calls that work across kinds.
type Kind string

// Entity kinds, as Cove names them.
const (
	KindVideo     Kind = "video"
	KindImage     Kind = "image"
	KindAudio     Kind = "audio"
	KindText      Kind = "text"
	KindGallery   Kind = "gallery"
	KindGroup     Kind = "group"
	KindPerformer Kind = "performer"
	KindStudio    Kind = "studio"
	KindTag       Kind = "tag"
	KindSegment   Kind = "segment"
	KindFace      Kind = "face"
	KindFile      Kind = "file" // only in content rules and access overrides
)

// plural is the kind's collection in Cove's paths.
func (k Kind) plural() string {
	if k == KindGallery {
		return "galleries"
	}
	return string(k) + "s"
}

// Engagement is the token's user's activity on one entity: Cove keeps
// favorites, ratings, plays and likes per user.
type Engagement struct {
	HostID           int        `json:"hostId"`
	Favorite         bool       `json:"isFavorite"`
	Rating           *int       `json:"rating"`
	ResumeTime       float64    `json:"resumeTime"`
	PlayDuration     float64    `json:"playDuration"`
	PlayCount        int        `json:"playCount"`
	LastPlayedAt     *time.Time `json:"lastPlayedAt"`
	LikeCount        int        `json:"likeCount"`
	DerivedLikeCount int        `json:"derivedLikeCount"`
	LastLikedAt      *time.Time `json:"lastLikedAt"`
	PageVisitCount   int        `json:"pageVisitCount"`
	CompleteCount    int        `json:"completeCount"`
}

// Engagement returns the user's activity on one entity.
func (c *Client) Engagement(ctx context.Context, kind Kind, id int) (*Engagement, error) {
	var e Engagement
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/engagement/%s/%d", kind, id), nil, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// Engagements returns the user's activity on many entities of one kind, once
// per id, in no given order: match by HostID. A missing entity has a zero one.
func (c *Client) Engagements(ctx context.Context, kind Kind, ids ...int) ([]Engagement, error) {
	if len(ids) == 0 {
		return nil, errors.New("cove: engagements need ids")
	}
	var out []Engagement
	return out, c.do(ctx, http.MethodPost, "/api/engagement/batch", map[string]any{"hostType": kind, "hostIds": ids}, &out)
}

// Ratings returns the user's ratings of one entity by aspect ("overall"
// and any others Cove's UI rates).
func (c *Client) Ratings(ctx context.Context, kind Kind, id int) (map[string]int, error) {
	var out struct {
		Ratings map[string]int `json:"ratings"`
	}
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/engagement/%s/%d/ratings", kind, id), nil, &out); err != nil {
		return nil, err
	}
	return out.Ratings, nil
}

// SetRating sets the user's rating of one aspect of an entity ("overall"
// when aspect is empty), 0 to 100.
func (c *Client) SetRating(ctx context.Context, kind Kind, id int, aspect string, value int) (*Engagement, error) {
	if err := checkRating(&value); err != nil {
		return nil, err
	}
	return c.putRating(ctx, kind, id, aspect, &value)
}

// ClearRating removes the user's rating of one aspect of an entity.
func (c *Client) ClearRating(ctx context.Context, kind Kind, id int, aspect string) (*Engagement, error) {
	return c.putRating(ctx, kind, id, aspect, nil)
}

func (c *Client) putRating(ctx context.Context, kind Kind, id int, aspect string, value *int) (*Engagement, error) {
	body := map[string]any{"value": value}
	if aspect != "" {
		body["aspect"] = aspect
	}
	var e Engagement
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/engagement/%s/%d/rating", kind, id), body, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// SetFavorite marks or unmarks an entity as one of the user's favorites.
func (c *Client) SetFavorite(ctx context.Context, kind Kind, id int, favorite bool) (*Engagement, error) {
	var e Engagement
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/engagement/%s/%d/favorite", kind, id), map[string]bool{"isFavorite": favorite}, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// Interaction is one thing the user did, as Cove's UI records it.
type Interaction struct {
	ID int `json:"id"`
	// HostType may also be "search" or "collection".
	HostType Kind `json:"hostType"`
	HostID   *int `json:"hostId"`
	// Kind is Cove's name for the interaction: "opendetail", "pagevisit",
	// "seek", "searchquery", … (likes have their own calls).
	Kind string          `json:"kind"`
	At   time.Time       `json:"at"`
	Meta json.RawMessage `json:"meta"`
}

// RecordInteraction records that the user did kind on an entity (hostID 0
// for a host type with none, such as "search"); meta is optional JSON.
func (c *Client) RecordInteraction(ctx context.Context, hostType Kind, hostID int, kind string, meta json.RawMessage) error {
	body := map[string]any{"hostType": hostType, "hostId": nil, "kind": kind}
	if hostID > 0 {
		body["hostId"] = hostID
	}
	if len(meta) > 0 {
		body["meta"] = meta
	}
	return c.do(ctx, http.MethodPost, "/api/engagement/interactions", body, nil)
}

// Interactions returns the user's latest interactions, newest first, at most
// limit (Cove's default, 100, when not positive; it gives at most 500).
// hostType and hostID narrow them to one entity; "search" and "collection" go
// without an id.
func (c *Client) Interactions(ctx context.Context, hostType Kind, hostID, limit int) ([]Interaction, error) {
	v := url.Values{}
	if hostType != "" {
		v.Set("hostType", string(hostType))
	}
	if hostID > 0 {
		v.Set("hostId", strconv.Itoa(hostID))
	}
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	var out []Interaction
	return out, c.do(ctx, http.MethodGet, withQuery("/api/engagement/interactions", v), nil, &out)
}

// ResetAllActivity removes the user's watch history on every entity: plays,
// sessions and what Cove derived from them. Ratings, likes and favorites
// stay. It returns how many entities it reset.
func (c *Client) ResetAllActivity(ctx context.Context) (int, error) {
	var out struct {
		Reset int `json:"reset"`
	}
	return out.Reset, c.do(ctx, http.MethodPost, "/api/engagement/activity/reset-all", nil, &out)
}

// RecordPlay counts one play of the video for the user.
func (c *Client) RecordPlay(ctx context.Context, videoID int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/play", videoID), nil, nil)
}

// RemovePlay takes back the user's latest play of the video, **and deletes the
// latest watching session with it**, which may be from another play:
// [Client.RecordPlay] makes none.
func (c *Client) RemovePlay(ctx context.Context, videoID int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/videos/%d/play", videoID), nil, nil)
}

// ResetPlays removes the user's plays of the video for good, with their
// dates: the play and completion counts, and all that [Client.ResetActivity]
// removes.
func (c *Client) ResetPlays(ctx context.Context, videoID int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/videos/%d/play/reset", videoID), nil, nil)
}

// AddLike adds one like by the user (videos, images, audio and texts) and
// returns the new count.
func (c *Client) AddLike(ctx context.Context, kind Kind, id int) (int, error) {
	var n int
	return n, c.do(ctx, http.MethodPost, fmt.Sprintf("/api/%s/%d/like", kind.plural(), id), nil, &n)
}

// AddLikeAt adds a like dated at, which must be in the past, and returns the
// new count.
func (c *Client) AddLikeAt(ctx context.Context, kind Kind, id int, at time.Time) (int, error) {
	var n int
	return n, c.do(ctx, http.MethodPost, fmt.Sprintf("/api/%s/%d/like/historical", kind.plural(), id), map[string]string{"at": at.UTC().Format(time.RFC3339Nano)}, &n)
}

// RemoveLike takes back the user's latest like.
func (c *Client) RemoveLike(ctx context.Context, kind Kind, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/%s/%d/like", kind.plural(), id), nil, nil)
}

// RemoveLikeAt removes the like recorded at at, as [History] lists it.
func (c *Client) RemoveLikeAt(ctx context.Context, kind Kind, id int, at time.Time) error {
	path := fmt.Sprintf("/api/%s/%d/like/history?at=%s", kind.plural(), id, url.QueryEscape(at.UTC().Format(time.RFC3339Nano)))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// ResetLikes removes all of the user's likes.
func (c *Client) ResetLikes(ctx context.Context, kind Kind, id int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/%s/%d/like/reset", kind.plural(), id), nil, nil)
}

// ResetActivity removes the user's sessions, resume position, watched time and
// last watched date of one video or audio. The play and completion counts stay, as do likes,
// ratings and favorites: see [Client.ResetPlays] and [Client.ResetAllActivity].
func (c *Client) ResetActivity(ctx context.Context, kind Kind, id int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/%s/%d/activity/reset", kind.plural(), id), nil, nil)
}

// History is the user's plays, likes and watching of one entity.
type History struct {
	Plays  []time.Time        `json:"playHistory"`
	Likes  []time.Time        `json:"likeHistory"`
	Events []InteractionEvent `json:"events"`
	// Watched is every stretch watched, merged across sessions.
	Watched              []PlaybackInterval `json:"allTimeWatchedIntervals"`
	TotalDistinctWatched *float64           `json:"totalDistinctWatchedSec"`
	Sessions             []PlaybackSession  `json:"sessions"`
}

// InteractionEvent is one interaction in a [History].
type InteractionEvent struct {
	Kind string          `json:"kind"`
	At   time.Time       `json:"at"`
	Meta json.RawMessage `json:"meta"`
}

// PlaybackInterval is a stretch of media watched, in seconds.
type PlaybackInterval struct {
	StartSec   float64   `json:"startSec"`
	EndSec     float64   `json:"endSec"`
	RecordedAt time.Time `json:"recordedAt"`
}

// PlaybackSession is one sitting of watching.
type PlaybackSession struct {
	ID               string             `json:"sessionId"`
	StartedAt        time.Time          `json:"startedAt"`
	LastSeenAt       time.Time          `json:"lastSeenAt"`
	EndedAt          *time.Time         `json:"endedAt"`
	State            string             `json:"state"`
	MediaDurationSec float64            `json:"mediaDurationSec"`
	TotalWatchedSec  float64            `json:"totalWatchedSec"`
	LastPositionSec  *float64           `json:"lastPositionSec"`
	Completed        bool               `json:"isCompleted"`
	Intervals        []PlaybackInterval `json:"intervals"`
}

// History returns the user's history of one entity (videos, images, audio
// and texts).
func (c *Client) History(ctx context.Context, kind Kind, id int) (*History, error) {
	var h History
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/%s/%d/history", kind.plural(), id), nil, &h); err != nil {
		return nil, err
	}
	return &h, nil
}
