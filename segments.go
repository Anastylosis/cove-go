package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Segment is a stretch of a video, or an instant when EndSec is nil, marked
// by hand or by a source such as an AI run.
type Segment struct {
	ID       int      `json:"id"`
	HostType Kind     `json:"hostType"`
	HostID   int      `json:"hostId"` // the video
	StartSec float64  `json:"startSec"`
	EndSec   *float64 `json:"endSec"`
	Title    *string  `json:"title"`
	TagID    *int     `json:"tagId"`
	TagName  *string  `json:"tagName"`
	// Kind says what is marked: "tag", "performer", "face", … or any other
	// name.
	Kind  *string `json:"kind"`
	RefID *int64  `json:"refId"` // what Kind refers to, such as a performer
	// Payload is the source's own JSON.
	Payload     json.RawMessage `json:"payload"`
	SourceKey   string          `json:"sourceKey"` // "user" by hand
	SourceRunID *string         `json:"sourceRunId"`
	Confidence  *float64        `json:"confidence"`
	ColorHint   *string         `json:"colorHint"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	// Only [Client.GetSegment] and [Client.FindSegments] fill these.
	HostTitle     *string `json:"hostTitle"`
	RefLabel      *string `json:"refLabel"`
	PerformerID   *int    `json:"performerId"`
	PerformerName *string `json:"performerName"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Lists leave it out.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

// SegmentCreate is a new segment of a video. Empty fields are not sent.
type SegmentCreate struct {
	StartSec float64  `json:"startSec"`
	EndSec   *float64 `json:"endSec,omitempty"` // nil marks an instant
	Title    string   `json:"title,omitempty"`
	TagID    int      `json:"tagId,omitempty"`
	// Kind is free; "tag" needs a TagID.
	Kind        string          `json:"kind,omitempty"`
	RefID       int64           `json:"refId,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	SourceKey   string          `json:"sourceKey,omitempty"` // "user" when empty
	SourceRunID string          `json:"sourceRunId,omitempty"`
	Confidence  *float64        `json:"confidence,omitempty"`
	ColorHint   string          `json:"colorHint,omitempty"`
}

// SegmentUpdate changes a segment: nil leaves a field, blank strings are
// refused and clearing goes through [Client.ClearSegmentFields].
type SegmentUpdate struct {
	StartSec    *float64
	EndSec      *float64
	Title       *string
	TagID       *int
	Kind        *string
	RefID       *int64
	Payload     json.RawMessage
	SourceKey   *string
	SourceRunID *string
	Confidence  *float64
	ColorHint   *string
}

// SegmentField names a field [Client.ClearSegmentFields] can empty.
type SegmentField string

// Clearable segment fields.
const (
	SegmentFieldEnd         SegmentField = "endSec" // makes it an instant
	SegmentFieldTitle       SegmentField = "title"
	SegmentFieldTag         SegmentField = "tagId"
	SegmentFieldKind        SegmentField = "kind"
	SegmentFieldRef         SegmentField = "refId"
	SegmentFieldPayload     SegmentField = "payload"
	SegmentFieldSourceRunID SegmentField = "sourceRunId"
	SegmentFieldConfidence  SegmentField = "confidence"
	SegmentFieldColorHint   SegmentField = "colorHint"
)

// segmentPut is Cove's whole-segment replacement.
type segmentPut struct {
	StartSec    float64         `json:"startSec"`
	EndSec      *float64        `json:"endSec"`
	TagID       *int            `json:"tagId"`
	Kind        *string         `json:"kind"`
	RefID       *int64          `json:"refId"`
	Payload     json.RawMessage `json:"payload,omitempty"` // left out: none
	SourceKey   string          `json:"sourceKey"`
	SourceRunID *string         `json:"sourceRunId"`
	Confidence  *float64        `json:"confidence"`
	Title       *string         `json:"title"`
	ColorHint   *string         `json:"colorHint"`
}

// VideoSegments returns a video's segments by start time.
func (c *Client) VideoSegments(ctx context.Context, videoID int) ([]Segment, error) {
	var out []Segment
	return out, c.do(ctx, http.MethodGet, segmentsPath(videoID), nil, &out)
}

// GetVideoSegment returns one segment of a video; [Client.GetSegment] needs
// no video and returns more.
func (c *Client) GetVideoSegment(ctx context.Context, videoID, id int) (*Segment, error) {
	return itemCall[Segment](ctx, c, http.MethodGet, segmentPath(videoID, id), nil)
}

// CreateSegment marks a segment of a video and returns it.
func (c *Client) CreateSegment(ctx context.Context, videoID int, s SegmentCreate) (*Segment, error) {
	return itemCall[Segment](ctx, c, http.MethodPost, segmentsPath(videoID), s)
}

// UpdateSegment applies u and returns the segment as saved. Cove replaces a
// segment whole, so this reads it first: a change made by someone else in
// between is lost. Cove may then note a payload as edited by the user even if u
// leaves it.
func (c *Client) UpdateSegment(ctx context.Context, videoID, id int, u SegmentUpdate) (*Segment, error) {
	if err := refuseBlank("ClearSegmentFields", map[string]*string{"title": u.Title, "kind": u.Kind,
		"sourceKey": u.SourceKey, "sourceRunId": u.SourceRunID, "colorHint": u.ColorHint}); err != nil {
		return nil, err
	}
	return c.replaceSegment(ctx, videoID, id, func(p *segmentPut) {
		if u.StartSec != nil {
			p.StartSec = *u.StartSec
		}
		if u.SourceKey != nil {
			p.SourceKey = *u.SourceKey
		}
		if u.Payload != nil {
			p.Payload = u.Payload
		}
		setIf(&p.EndSec, u.EndSec)
		setIf(&p.TagID, u.TagID)
		setIf(&p.Kind, u.Kind)
		setIf(&p.RefID, u.RefID)
		setIf(&p.SourceRunID, u.SourceRunID)
		setIf(&p.Confidence, u.Confidence)
		setIf(&p.Title, u.Title)
		setIf(&p.ColorHint, u.ColorHint)
	})
}

func setIf[T any](dst **T, v *T) {
	if v != nil {
		*dst = v
	}
}

// ClearSegmentFields empties the named fields, reading the segment first as
// [Client.UpdateSegment] does.
func (c *Client) ClearSegmentFields(ctx context.Context, videoID, id int, fields ...SegmentField) (*Segment, error) {
	allowed := []SegmentField{SegmentFieldEnd, SegmentFieldTitle, SegmentFieldTag, SegmentFieldKind, SegmentFieldRef,
		SegmentFieldPayload, SegmentFieldSourceRunID, SegmentFieldConfidence, SegmentFieldColorHint}
	if _, err := clearBody("segment", allowed, fields); err != nil {
		return nil, err
	}
	return c.replaceSegment(ctx, videoID, id, func(p *segmentPut) {
		empty := map[SegmentField]func(){
			SegmentFieldEnd:         func() { p.EndSec = nil },
			SegmentFieldTitle:       func() { p.Title = nil },
			SegmentFieldTag:         func() { p.TagID = nil },
			SegmentFieldKind:        func() { p.Kind = nil },
			SegmentFieldRef:         func() { p.RefID = nil },
			SegmentFieldPayload:     func() { p.Payload = nil },
			SegmentFieldSourceRunID: func() { p.SourceRunID = nil },
			SegmentFieldConfidence:  func() { p.Confidence = nil },
			SegmentFieldColorHint:   func() { p.ColorHint = nil },
		}
		for _, f := range fields {
			empty[f]()
		}
	})
}

func (c *Client) replaceSegment(ctx context.Context, videoID, id int, change func(*segmentPut)) (*Segment, error) {
	s, err := c.GetVideoSegment(ctx, videoID, id)
	if err != nil {
		return nil, err
	}
	p := segmentPut{s.StartSec, s.EndSec, s.TagID, s.Kind, s.RefID, s.Payload, s.SourceKey, s.SourceRunID, s.Confidence, s.Title, s.ColorHint}
	if string(p.Payload) == "null" {
		p.Payload = nil
	}
	change(&p)
	return itemCall[Segment](ctx, c, http.MethodPut, segmentPath(videoID, id), p)
}

// DeleteSegment deletes a segment, not the video.
func (c *Client) DeleteSegment(ctx context.Context, videoID, id int) error {
	return c.do(ctx, http.MethodDelete, segmentPath(videoID, id), nil, nil)
}

func segmentsPath(videoID int) string { return itemPath(KindVideo, videoID) + "/segments" }

func segmentPath(videoID, id int) string {
	return fmt.Sprintf("%s/%d", segmentsPath(videoID), id)
}

// SegmentFilter narrows [Client.FindSegments]. The zero value matches every
// segment.
type SegmentFilter struct {
	TitleIncludes string // a substring of the title, case-insensitively
	Kind          string // exactly this kind
	SourceKey     string // from exactly this source
	VideoIDs      []int  // of any of these videos
	TagIDs        []int  // with any of these tags
	PerformerIDs  []int  // of any of these performers
	// Criteria passes any of Cove's segment criteria as they are, merged in
	// last, as for [VideoFilter.Criteria].
	Criteria map[string]any
}

func (f SegmentFilter) object() map[string]any {
	o := itemFilter{title: f.TitleIncludes, performers: f.PerformerIDs, tags: f.TagIDs}.object()
	if f.Kind != "" {
		o["kindCriterion"] = stringCriterion{Value: f.Kind, Modifier: "equals"}
	}
	if f.SourceKey != "" {
		o["sourceKeyCriterion"] = stringCriterion{Value: f.SourceKey, Modifier: "equals"}
	}
	if len(f.VideoIDs) > 0 {
		o["videosCriterion"] = multiIDCriterion{Value: f.VideoIDs, Modifier: "includes"}
	}
	for k, v := range f.Criteria {
		o[k] = v
	}
	return o
}

// GetSegment returns one segment by id; a missing id gives [ErrNotFound].
func (c *Client) GetSegment(ctx context.Context, id int) (*Segment, error) {
	return itemCall[Segment](ctx, c, http.MethodGet, itemPath(KindSegment, id), nil)
}

// FindSegments returns one page of segments across videos (1-based, at most
// [MaxPerPage]) plus the total count, oldest first.
func (c *Client) FindSegments(ctx context.Context, f SegmentFilter, o ListOptions) ([]Segment, int, error) {
	return findItems[Segment](ctx, c, KindSegment, f.object(), o)
}

// FindAllSegments returns every segment matching f, oldest first. On an error
// the pages already read are returned with it.
func (c *Client) FindAllSegments(ctx context.Context, f SegmentFilter) ([]Segment, error) {
	return findAllPages(func(pageNum int) ([]Segment, int, error) {
		return c.FindSegments(ctx, f, ListOptions{Page: pageNum})
	})
}

// SegmentTotals counts the segments matching f and adds up their length,
// without listing them.
func (c *Client) SegmentTotals(ctx context.Context, f SegmentFilter) (*Totals, error) {
	return c.totals(ctx, KindSegment, f.object())
}

// RemoveTagFromSegments takes the tag off the listed segments that carry it and
// returns how many did. A segment of kind "tag" is deleted: without its tag
// it marks nothing.
func (c *Client) RemoveTagFromSegments(ctx context.Context, tagID int, segmentIDs []int) (int, error) {
	if len(segmentIDs) == 0 {
		return 0, errors.New("cove: removing a tag needs segments")
	}
	var out struct {
		Count int `json:"count"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/segments/bulk/remove-tag", map[string]any{"tagId": tagID, "ids": segmentIDs}, &out); err != nil {
		return 0, err
	}
	return out.Count, nil
}

// ValueCount is a value in use and how many segments have it.
type ValueCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// SegmentKinds returns the kinds segments have.
func (c *Client) SegmentKinds(ctx context.Context) ([]ValueCount, error) {
	var out []ValueCount
	return out, c.do(ctx, http.MethodGet, "/api/segments/kinds/distinct", nil, &out)
}

// SegmentSources returns the source keys segments have.
func (c *Client) SegmentSources(ctx context.Context) ([]ValueCount, error) {
	var out []ValueCount
	return out, c.do(ctx, http.MethodGet, "/api/segments/source-keys/distinct", nil, &out)
}

// Span is what a segment display profile, or a [SpanQuery], makes of a
// video's segments: neighbours merged into one stretch.
type Span struct {
	Key                string  `json:"spanKey"` // for [Client.GetSpan]
	HostType           Kind    `json:"hostType"`
	HostID             int     `json:"hostId"`
	StartSec           float64 `json:"startSec"`
	EndSec             float64 `json:"endSec"`
	SourceKey          *string `json:"sourceKey"`
	Kind               *string `json:"kind"`
	TagID              *int    `json:"tagId"`
	TagName            *string `json:"tagName"`
	ColorHint          *string `json:"colorHint"`
	Lane               *int    `json:"lane"`
	CollapsedToInstant bool    `json:"collapsedToInstant"`
	SegmentIDs         []int   `json:"segmentIds"`
}

// SpanSet is a video's spans under a display profile.
type SpanSet struct {
	Spans          []Span `json:"spans"`
	ProfileID      int    `json:"profileId"`
	ProfileVersion int    `json:"profileVersion"`
}

// VideoSpans returns a video's spans under a display profile, the default
// one when profileID is 0. Cove's own default hides spans under 10 seconds,
// but not instants, and joins gaps of up to 8.
func (c *Client) VideoSpans(ctx context.Context, videoID, profileID int) (*SpanSet, error) {
	return itemCall[SpanSet](ctx, c, http.MethodGet, withProfile(segmentsPath(videoID)+"/spans", profileID), nil)
}

// SpanDetail is one span with the stretches it was merged from.
type SpanDetail struct {
	Span           Span           `json:"span"`
	VideoID        int            `json:"videoId"`
	VideoTitle     *string        `json:"videoTitle"`
	Intervals      []SpanInterval `json:"intervals"`
	ProfileID      int            `json:"profileId"`
	ProfileVersion int            `json:"profileVersion"`
}

// SpanInterval is a stretch of a video, in seconds.
type SpanInterval struct {
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
}

// GetSpan returns one of a video's spans by its key, under the profile it
// came from (0: the default one).
func (c *Client) GetSpan(ctx context.Context, videoID int, key string, profileID int) (*SpanDetail, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("cove: a span needs its key")
	}
	path := itemPath(KindVideo, videoID) + "/spans/" + url.PathEscape(key)
	return itemCall[SpanDetail](ctx, c, http.MethodGet, withProfile(path, profileID), nil)
}

func withProfile(path string, profileID int) string {
	if profileID > 0 {
		path += fmt.Sprintf("?profile=%d", profileID)
	}
	return path
}

// Span query operators.
const (
	SpanUnion        SpanOperator = "union"        // where any operand has a segment
	SpanIntersection SpanOperator = "intersection" // where every operand has one
	SpanDifference   SpanOperator = "difference"   // where the first has one and no other does
)

// SpanOperator says how a [SpanQuery] combines its operands.
type SpanOperator string

// SpanQuery combines segments into spans.
type SpanQuery struct {
	Operator SpanOperator  `json:"operator"`
	Operands []SpanOperand `json:"operands"`
	// MergeGapSec joins spans this close; MinDurationSec drops shorter ones.
	// Nil takes the profile's; set both to 0 for the segments as they are.
	MergeGapSec    *float64 `json:"mergeGapSec,omitempty"`
	MinDurationSec *float64 `json:"minDurationSec,omitempty"`
}

// SpanOperand picks segments for a [SpanQuery]; set fields must all match.
type SpanOperand struct {
	SourceKey     string   `json:"sourceKey,omitempty"`
	Kind          string   `json:"kind,omitempty"`
	TagIDs        []int    `json:"tagIds,omitempty"`
	RefIDs        []int64  `json:"refIds,omitempty"`
	MinConfidence *float64 `json:"minConfidence,omitempty"`
}

func (q SpanQuery) check() error {
	if q.Operator == "" || len(q.Operands) == 0 {
		return errors.New("cove: a span query needs an operator and operands")
	}
	return nil
}

// QueryVideoSpans returns the spans q makes of a video's segments, under a
// display profile (0: the default one).
func (c *Client) QueryVideoSpans(ctx context.Context, videoID, profileID int, q SpanQuery) ([]Span, error) {
	if err := q.check(); err != nil {
		return nil, err
	}
	body, err := mergeJSON(q, spanProfile{profileID})
	if err != nil {
		return nil, err
	}
	var out struct {
		Spans []Span `json:"spans"`
	}
	if err := c.do(ctx, http.MethodPost, segmentsPath(videoID)+"/spans/query", body, &out); err != nil {
		return nil, err
	}
	return out.Spans, nil
}

type spanProfile struct {
	ProfileID int `json:"profile,omitempty"`
}

// SpanSearch picks spans across videos. The zero value matches every span
// under the default display profile.
type SpanSearch struct {
	ProfileID int `json:"profile,omitempty"`
	// Derived makes the spans instead of the profile.
	Derived       *SpanQuery `json:"derivedQuery,omitempty"`
	Query         string     `json:"q,omitempty"` // Cove's text search
	VideoTitle    string     `json:"videoTitle,omitempty"`
	VideoIDs      []int      `json:"videoIds,omitempty"`
	ExcludeVideos []int      `json:"excludeVideoIds,omitempty"`
	TagIDs        []int      `json:"tagIds,omitempty"`
	PerformerIDs  []int      `json:"performerIds,omitempty"`
	Kind          string     `json:"kind,omitempty"`
	SourceKey     string     `json:"sourceKey,omitempty"`
	// Criteria passes any other of Cove's search fields as they are
	// ("durationSec", "durationModifier", …), merged in last.
	Criteria map[string]any `json:"-"`
}

func (s SpanSearch) body(more map[string]any) (map[string]json.RawMessage, error) {
	if s.Derived != nil {
		if err := s.Derived.check(); err != nil {
			return nil, err
		}
	}
	type plain SpanSearch
	return mergeJSON(plain(s), more, s.Criteria)
}

// FoundSpan is a span with its video.
type FoundSpan struct {
	Span           Span       `json:"span"`
	VideoID        int        `json:"videoId"`
	VideoTitle     *string    `json:"videoTitle"`
	VideoUpdatedAt *time.Time `json:"videoUpdatedAt"`
	ProfileID      int        `json:"profileId"`
	Confidence     *float64   `json:"confidence"`
	// CoverSegmentID is the segment whose image shows the span.
	CoverSegmentID *int           `json:"coverSegmentId"`
	Reference      *SpanReference `json:"reference"`
}

// SpanReference is the face or performer a span shows.
type SpanReference struct {
	FaceID        *int    `json:"faceId"`
	FaceLabel     *string `json:"faceLabel"`
	FaceSourceKey *string `json:"faceSourceKey"`
	PerformerID   *int    `json:"performerId"`
	PerformerName *string `json:"performerName"`
}

// SpanPage is a page of [Client.FindSpans].
type SpanPage struct {
	Items []FoundSpan `json:"items"`
	// TotalCount is -1 when Cove stopped before counting them all;
	// [Client.CountSpans] counts.
	TotalCount int  `json:"totalCount"`
	HasMore    bool `json:"hasMore"`
	// PendingVideoCount is how many videos Cove has not indexed yet, whose
	// spans are missing here.
	PendingVideoCount int `json:"pendingVideoCount"`
}

// FindSpans returns one page (at most 100) of the spans matching s, by when
// their video was created, unless o.Sort is "start_sec", "duration", "tag_name",
// "host_title", "random", …. With s.VideoIDs an order by the video is by its id,
// and with s.Derived videos created or titled the same come in no fixed order.
// TotalCount is often -1: go by HasMore. The text to search for belongs in s.
func (c *Client) FindSpans(ctx context.Context, s SpanSearch, o ListOptions) (*SpanPage, error) {
	f, err := o.find(listRules{max: 100, noQuery: true, sort: entityList.sort})
	if err != nil {
		return nil, err
	}
	more := map[string]any{"page": f.Page, "perPage": f.PerPage, "direction": f.Direction, "sort": f.Sort}
	if f.Seed != 0 {
		more["seed"] = f.Seed
	}
	body, err := s.body(more)
	if err != nil {
		return nil, err
	}
	return itemCall[SpanPage](ctx, c, http.MethodPost, "/api/segments/spans/search", body)
}

// SpanTotals is the size of a set of spans.
type SpanTotals struct {
	Count             int     `json:"totalCount"`
	DurationSec       float64 `json:"duration"`
	PendingVideoCount int     `json:"pendingVideoCount"` // as in [SpanPage]
}

// CountSpans counts the spans matching s and adds up their length.
func (c *Client) CountSpans(ctx context.Context, s SpanSearch) (*SpanTotals, error) {
	body, err := s.body(nil)
	if err != nil {
		return nil, err
	}
	return itemCall[SpanTotals](ctx, c, http.MethodPost, "/api/segments/spans/count", body)
}
