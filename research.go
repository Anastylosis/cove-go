package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// MatchSignal is one piece of evidence behind a candidate's confidence.
type MatchSignal struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Detail *string `json:"detail"`
	// Weight is positive for the candidate, negative against it, zero for a
	// note.
	Weight float64 `json:"weight"`
}

// MatchSourceError is a metadata server research could not ask, and why.
type MatchSourceError struct {
	Source  string `json:"source"`
	Message string `json:"message"`
}

// ResearchPreview is what research finds for one entity now, best first.
// Nothing is applied or stored.
type ResearchPreview[T any] struct {
	// Threshold is the confidence, 0 to 1, at which a run applies a
	// candidate.
	Threshold    float64            `json:"threshold"`
	Candidates   []T                `json:"candidates"`
	SourceErrors []MatchSourceError `json:"sourceErrors"`
}

// ResearchQuery narrows a research preview. The zero value asks every
// configured server with what the entity already holds.
type ResearchQuery struct {
	Term string // search for these words instead
	// Endpoints limit and order the servers asked; Cove refuses one it is
	// not configured with.
	Endpoints []string
}

func (q ResearchQuery) encode() string {
	v := url.Values{}
	if q.Term != "" {
		v.Set("term", q.Term)
	}
	for _, e := range q.Endpoints {
		v.Add("endpoint", e)
	}
	if len(v) == 0 {
		return ""
	}
	return "?" + v.Encode()
}

// ResearchVideo returns what research finds for the video now.
func (c *Client) ResearchVideo(ctx context.Context, id int, q ResearchQuery) (*ResearchPreview[MetadataServerVideo], error) {
	return research[MetadataServerVideo](ctx, c, KindVideo, id, q)
}

// ResearchTag returns what research finds for the tag now.
func (c *Client) ResearchTag(ctx context.Context, id int, q ResearchQuery) (*ResearchPreview[MetadataServerTag], error) {
	return research[MetadataServerTag](ctx, c, KindTag, id, q)
}

// ResearchPerformer returns what research finds for the performer now.
func (c *Client) ResearchPerformer(ctx context.Context, id int, q ResearchQuery) (*ResearchPreview[MetadataServerPerformer], error) {
	return research[MetadataServerPerformer](ctx, c, KindPerformer, id, q)
}

// ResearchStudio returns what research finds for the studio now.
func (c *Client) ResearchStudio(ctx context.Context, id int, q ResearchQuery) (*ResearchPreview[MetadataServerStudio], error) {
	return research[MetadataServerStudio](ctx, c, KindStudio, id, q)
}

func research[T any](ctx context.Context, c *Client, kind Kind, id int, q ResearchQuery) (*ResearchPreview[T], error) {
	var p ResearchPreview[T]
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/%s/%d/research%s", kind.plural(), id, q.encode()), nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// MatchOutcome is how a research run ended for one entity.
type MatchOutcome string

// Research outcomes.
const (
	MatchApplied        MatchOutcome = "Applied"
	MatchWouldApply     MatchOutcome = "WouldApply" // a dry run
	MatchBelowThreshold MatchOutcome = "BelowThreshold"
	MatchNoCandidates   MatchOutcome = "NoCandidates"
	// MatchLinkQuestioned: the entity's link looks like another entry;
	// nothing was applied.
	MatchLinkQuestioned MatchOutcome = "LinkQuestioned"
	MatchFailed         MatchOutcome = "Failed" // a source could not be asked
)

// MatchResult is what the last research run found for an entity.
type MatchResult struct {
	Kind           Kind         `json:"-"`
	ID             int          `json:"-"`
	RunID          string       `json:"runId"`
	EvaluatedAt    time.Time    `json:"evaluatedAt"`
	Outcome        MatchOutcome `json:"outcome"`
	BestConfidence *float64     `json:"bestConfidence"`
	// Threshold is the confidence, 0 to 1, a candidate had to reach.
	Threshold       float64          `json:"threshold"`
	Candidates      []MatchCandidate `json:"candidates"`
	AppliedSource   *string          `json:"appliedSource"`
	AppliedRemoteID *string          `json:"appliedRemoteId"`
	Error           *string          `json:"error"`
}

// MatchCandidate is a candidate of a research run. Videos carry Title,
// StudioName and Date; other kinds Name and Disambiguation.
type MatchCandidate struct {
	Endpoint       string        `json:"endpoint"`
	SourceName     string        `json:"sourceName"`
	RemoteID       string        `json:"id"`
	Title          *string       `json:"title"`
	StudioName     *string       `json:"studioName"`
	Date           *string       `json:"date"`
	Name           string        `json:"name"`
	Disambiguation *string       `json:"disambiguation"`
	Confidence     float64       `json:"confidence"`
	Signals        []MatchSignal `json:"signals"`
}

func researchable(kind Kind) error {
	switch kind {
	case KindVideo, KindTag, KindPerformer, KindStudio:
		return nil
	}
	return fmt.Errorf("cove: no research for kind %q", kind)
}

// GetMatchResult returns what the last research run found for the entity,
// or nil when it has not been researched. Kind is a video, tag, performer
// or studio.
func (c *Client) GetMatchResult(ctx context.Context, kind Kind, id int) (*MatchResult, error) {
	if err := researchable(kind); err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/%s/%d/match-result", kind.plural(), id), nil, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	r := MatchResult{Kind: kind, ID: id}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// RejectMatch marks the entry remoteID on endpoint as not a match for the
// entity; later runs and searches leave it out. Kind is as for
// [Client.GetMatchResult].
func (c *Client) RejectMatch(ctx context.Context, kind Kind, id int, endpoint, remoteID string) error {
	if err := researchable(kind); err != nil {
		return err
	}
	if endpoint == "" || remoteID == "" {
		return errors.New("cove: a rejection needs an endpoint and a remote id")
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/%s/%d/match-rejections", kind.plural(), id),
		map[string]string{"endpoint": endpoint, "remoteId": remoteID}, nil)
}

// RestoreMatch takes back a [Client.RejectMatch].
func (c *Client) RestoreMatch(ctx context.Context, kind Kind, id int, endpoint, remoteID string) error {
	if err := researchable(kind); err != nil {
		return err
	}
	if endpoint == "" || remoteID == "" {
		return errors.New("cove: restoring a match needs an endpoint and a remote id")
	}
	q := url.Values{"endpoint": {endpoint}, "remoteId": {remoteID}}
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/%s/%d/match-rejections?%s", kind.plural(), id, q.Encode()), nil, nil)
}

// ResearchRun is a queued research run.
type ResearchRun struct {
	JobID     string `json:"jobId"`
	RunID     string `json:"runId"`
	ItemCount int    `json:"itemCount"`
}

// StartTagResearch queues a research run over the tags: each one's
// candidates from b.Sources (or b.Endpoint, or every configured server) are
// scored and the best applied when it reaches b.MinConfidence.
func (c *Client) StartTagResearch(ctx context.Context, b MetadataServerBatch) (*ResearchRun, error) {
	return c.startResearch(ctx, "tags", b, b)
}

// StartPerformerResearch queues a research run over the performers, as
// [Client.StartTagResearch].
func (c *Client) StartPerformerResearch(ctx context.Context, b MetadataServerBatch) (*ResearchRun, error) {
	return c.startResearch(ctx, "performers", b, b)
}

// StartStudioResearch queues a research run over the studios, as
// [Client.StartTagResearch]. Cove creates the parent studios it finds unless
// skipParents is set.
func (c *Client) StartStudioResearch(ctx context.Context, b MetadataServerBatch, skipParents bool) (*ResearchRun, error) {
	body, err := mergeJSON(b, map[string]bool{"createParentStudios": !skipParents})
	if err != nil {
		return nil, err
	}
	return c.startResearch(ctx, "studios", b, body)
}

func (c *Client) startResearch(ctx context.Context, kind string, b MetadataServerBatch, body any) (*ResearchRun, error) {
	if len(b.IDs) == 0 && !b.All {
		return nil, errors.New("cove: research needs ids or All")
	}
	var r ResearchRun
	if err := c.do(ctx, http.MethodPost, "/api/"+kind+"/research", body, &r); err != nil {
		return nil, err
	}
	return &r, nil
}
