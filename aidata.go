package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// AIRunStatus is how an AI run stands.
type AIRunStatus string

// AI run statuses.
const (
	AIRunPending   AIRunStatus = "pending"
	AIRunRunning   AIRunStatus = "running"
	AIRunCompleted AIRunStatus = "completed"
	AIRunFailed    AIRunStatus = "failed"
	AIRunCancelled AIRunStatus = "cancelled"
)

// AIRun is one analysis of one item by an extension.
type AIRun struct {
	ID               int         `json:"id"`
	RunKey           string      `json:"runKey"` // the SourceRunID of what it made
	SourceKey        string      `json:"sourceKey"`
	TargetType       Kind        `json:"targetType"` // video, image, performer or face
	TargetID         int         `json:"targetId"`
	Trigger          *string     `json:"trigger"`
	JobID            *string     `json:"jobId"`
	Status           AIRunStatus `json:"status"`
	StartedAt        time.Time   `json:"startedAt"`
	CompletedAt      *time.Time  `json:"completedAt"`
	LoadPolicy       *string     `json:"loadPolicy"`
	FrameIntervalSec *float64    `json:"frameIntervalSec"`
	VR               *bool       `json:"vr"`
	// Request, Models and Summary are the extension's own JSON.
	Request   json.RawMessage `json:"request"`
	Models    json.RawMessage `json:"models"`
	Summary   json.RawMessage `json:"summary"`
	Error     *string         `json:"error"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// AIRunFilter picks AI runs; empty fields match all.
type AIRunFilter struct {
	TargetType Kind
	TargetID   int
	SourceKey  string
	RunKey     string
	Status     AIRunStatus
}

const maxAIPage = 250

// aiPage sets the page, which Cove cuts to 250 items.
func aiPage(v url.Values, pageNum, perPage int) {
	v.Set("page", strconv.Itoa(max(pageNum, 1)))
	if perPage < 1 || perPage > maxAIPage {
		perPage = maxAIPage
	}
	v.Set("perPage", strconv.Itoa(perPage))
}

func setValues(v url.Values, kv map[string]string) {
	for k, x := range kv {
		if x != "" {
			v.Set(k, x)
		}
	}
}

func setID(v url.Values, name string, id int) {
	if id != 0 {
		v.Set(name, strconv.Itoa(id))
	}
}

func getPage[T any](ctx context.Context, c *Client, path string, v url.Values) ([]T, int, error) {
	var p page[T]
	err := c.do(ctx, http.MethodGet, withQuery(path, v), nil, &p)
	return p.Items, p.TotalCount, err
}

// FindAIRuns returns one page of AI runs (1-based, at most 250), newest
// first, and how many match.
func (c *Client) FindAIRuns(ctx context.Context, f AIRunFilter, pageNum, perPage int) ([]AIRun, int, error) {
	v := url.Values{}
	setValues(v, map[string]string{"targetType": string(f.TargetType), "sourceKey": f.SourceKey, "runKey": f.RunKey, "status": string(f.Status)})
	setID(v, "targetId", f.TargetID)
	aiPage(v, pageNum, perPage)
	return getPage[AIRun](ctx, c, "/api/ai-runs", v)
}

// GetAIRun returns one AI run.
func (c *Client) GetAIRun(ctx context.Context, id int) (*AIRun, error) {
	return itemCall[AIRun](ctx, c, http.MethodGet, fmt.Sprintf("/api/ai-runs/%d", id), nil)
}

// AIRunFacets is what [AIRunFilter] can pick from.
type AIRunFacets struct {
	Sources []AIRunSource `json:"sources"`
	Models  []AIRunModel  `json:"models"` // of completed runs
}

// AIRunSource is an extension that ran.
type AIRunSource struct {
	SourceKey string `json:"sourceKey"`
	RunCount  int    `json:"runCount"`
}

// AIRunModel is a model used.
type AIRunModel struct {
	Key  string  `json:"key"`
	Name *string `json:"name"` // nil when it is the Key
}

// AIRunFacets returns the sources that analyzed one kind (video, image,
// performer or face) and the models used, only one source's when sourceKey is
// not empty. Cove may be 30 seconds behind.
func (c *Client) AIRunFacets(ctx context.Context, target Kind, sourceKey string) (*AIRunFacets, error) {
	switch target {
	case KindVideo, KindImage, KindPerformer, KindFace:
	default: // Cove would take none for videos
		return nil, fmt.Errorf("cove: no AI runs are about %q", target)
	}
	v := url.Values{"targetType": {string(target)}, "include": {"models"}}
	setValues(v, map[string]string{"sourceKey": sourceKey})
	return itemCall[AIRunFacets](ctx, c, http.MethodGet, withQuery("/api/ai-runs/facets", v), nil)
}

// Modality is what an [Embedding] was made from.
type Modality string

// Modalities.
const (
	ModalityVisual Modality = "visual"
	ModalityAudio  Modality = "audio"
	ModalityFace   Modality = "face"
	ModalityText   Modality = "text"
	ModalityOther  Modality = "other"
)

// EmbeddingRef is an [Embedding] without its vector.
type EmbeddingRef struct {
	HostType Kind `json:"hostType"` // video, image, performer, face or segment
	HostID   int  `json:"hostId"`
	// Kind names the model; those of one KindFamily can be compared.
	Kind         string   `json:"kind"`
	KindFamily   *string  `json:"kindFamily"`
	Modality     Modality `json:"modality"`
	IsSemantic   bool     `json:"isSemantic"`
	SectionIndex int      `json:"sectionIndex"`
	StartSec     *float64 `json:"startSec"`
	EndSec       *float64 `json:"endSec"`
	SourceKey    string   `json:"sourceKey"`
	SourceRunID  *string  `json:"sourceRunId"`
}

// Embedding is a vector an AI model made of an item or a part of it. Alike
// items have vectors close to each other.
type Embedding struct {
	ID int `json:"id"`
	EmbeddingRef
	Dim       int             `json:"dim"`
	Vector    []float32       `json:"vector"`
	Meta      json.RawMessage `json:"meta"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// EmbeddingFilter picks embeddings; empty fields match all.
type EmbeddingFilter struct {
	HostType    Kind
	HostID      int
	Kind        string
	KindFamily  string
	SourceKey   string
	SourceRunID string
}

// FindEmbeddings returns one page of embeddings (1-based, at most 250),
// newest first, and how many match. Cove does not order embeddings saved
// together, so pages can repeat or skip some: check their ids against the
// total, or narrow f to one item.
func (c *Client) FindEmbeddings(ctx context.Context, f EmbeddingFilter, pageNum, perPage int) ([]Embedding, int, error) {
	v := url.Values{}
	setValues(v, map[string]string{"hostType": string(f.HostType), "kind": f.Kind, "kindFamily": f.KindFamily, "sourceKey": f.SourceKey, "sourceRunId": f.SourceRunID})
	setID(v, "hostId", f.HostID)
	aiPage(v, pageNum, perPage)
	return getPage[Embedding](ctx, c, "/api/embeddings", v)
}

// GetEmbedding returns one embedding.
func (c *Client) GetEmbedding(ctx context.Context, id int) (*Embedding, error) {
	return itemCall[Embedding](ctx, c, http.MethodGet, fmt.Sprintf("/api/embeddings/%d", id), nil)
}

// EmbeddingSearch looks for the embeddings closest to a vector or a text. The
// other fields narrow it when set.
type EmbeddingSearch struct {
	// Vector only finds embeddings of its own length; without any, the answer
	// is empty.
	Vector []float32 `json:"queryVector,omitempty"`
	// Text needs KindFamily, and an extension that can read text for it: else
	// [ErrConflict].
	Text       string   `json:"queryText,omitempty"`
	KindFamily string   `json:"kindFamily,omitempty"`
	Kind       string   `json:"kind,omitempty"`
	HostType   Kind     `json:"hostType,omitempty"`
	HostID     int      `json:"hostId,omitempty"`
	Modality   Modality `json:"modality,omitempty"`
	IsSemantic *bool    `json:"isSemantic,omitempty"`
	SourceKey  string   `json:"sourceKey,omitempty"`
	Limit      int      `json:"k,omitempty"` // 20 when 0, at most 100
}

// EmbeddingMatch is an embedding found by [Client.SearchEmbeddings].
type EmbeddingMatch struct {
	EmbeddingID int `json:"embeddingId"`
	EmbeddingRef
	Distance float64 `json:"distance"`
}

// SearchEmbeddings returns the closest embeddings, the closest first.
func (c *Client) SearchEmbeddings(ctx context.Context, s EmbeddingSearch) ([]EmbeddingMatch, error) {
	if (len(s.Vector) == 0) == (strings.TrimSpace(s.Text) == "") {
		return nil, errors.New("cove: an embedding search needs a vector or a text, not both")
	}
	if len(s.Vector) == 0 && strings.TrimSpace(s.KindFamily) == "" {
		return nil, errors.New("cove: searching embeddings by text needs a KindFamily")
	}
	var out []EmbeddingMatch
	return out, c.do(ctx, http.MethodPost, "/api/embeddings/search", s, &out)
}

// AIDataKind is a kind of data AI extensions save.
type AIDataKind string

// AI data kinds. AIRuns is only a result of [Client.PurgeAIData].
const (
	AIEmbeddings      AIDataKind = "embedding"
	AIDetections      AIDataKind = "detection"
	AISegments        AIDataKind = "segment"
	AITagApplications AIDataKind = "tagApplication"
	AIFaces           AIDataKind = "face"
	AIShotSets        AIDataKind = "shotSet"
	AIRuns            AIDataKind = "aiRun"
)

// AIDataScope picks AI data; every set field must match. **Cove does not tell
// what a person made from what an AI did**: a scope without a SourceKey takes
// in what was made by hand. Handmade tags, segments and detections have the
// SourceKey "user", a face what its creator gave, and shot sets edited by hand
// keep their source.
type AIDataScope struct {
	SourceKey   string       `json:"sourceKey,omitempty"`
	SourceRunID string       `json:"sourceRunId,omitempty"` // an [AIRun].RunKey
	Model       string       `json:"model,omitempty"`
	Modality    Modality     `json:"modality,omitempty"` // only embeddings
	HostType    Kind         `json:"hostType,omitempty"`
	HostID      int          `json:"hostId,omitempty"` // needs HostType
	Kinds       []AIDataKind `json:"kinds,omitempty"`  // all when empty
}

func (s AIDataScope) check() error {
	if s.HostID < 0 {
		return errors.New("cove: a negative HostID")
	}
	if s.HostID != 0 && s.HostType == "" {
		return errors.New("cove: AI data of one item needs its HostType as well: ids repeat between kinds")
	}
	if slices.Contains(s.Kinds, AIRuns) || s.HostType == KindFile {
		return errors.New("cove: AI data has no kind AIRuns and is not of files")
	}
	for _, x := range []string{s.SourceKey, s.SourceRunID, s.Model} {
		if x != "" && strings.TrimSpace(x) == "" { // Cove would drop the condition
			return errors.New("cove: a blank source, run or model would match all AI data")
		}
	}
	return nil
}

// narrow reports whether s is less than a whole library's data. A HostType
// alone is not: its HostID may have been forgotten.
func (s AIDataScope) narrow() bool {
	return (s.SourceKey != "" || s.SourceRunID != "" || s.Model != "" || s.HostID != 0) && (s.HostType == "" || s.HostID != 0)
}

// AIDataSummary counts AI data.
type AIDataSummary struct {
	Items      []AIDataCount      `json:"items"`
	Totals     map[AIDataKind]int `json:"totals"`
	TotalCount int                `json:"totalCount"`
}

// AIDataCount counts the AI data of one kind, source, run and model.
type AIDataCount struct {
	Kind        AIDataKind `json:"kind"`
	Detail      *string    `json:"detail"`
	SourceKey   string     `json:"sourceKey"`
	SourceRunID *string    `json:"sourceRunId"`
	Model       *string    `json:"model"`
	HostType    Kind       `json:"hostType"`
	Count       int        `json:"count"`
}

// AIDataSummary counts the AI data in s; the zero value is all.
func (c *Client) AIDataSummary(ctx context.Context, s AIDataScope) (*AIDataSummary, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	kinds := make([]string, len(s.Kinds))
	for i, k := range s.Kinds {
		kinds[i] = string(k)
	}
	v := url.Values{}
	setValues(v, map[string]string{"sourceKey": s.SourceKey, "sourceRunId": s.SourceRunID, "model": s.Model,
		"modality": string(s.Modality), "hostType": string(s.HostType), "kinds": strings.Join(kinds, ",")})
	setID(v, "hostId", s.HostID)
	return itemCall[AIDataSummary](ctx, c, http.MethodGet, withQuery("/api/ai-data/summary", v), nil)
}

// AIDataPurge says what [Client.PurgeAIData] deletes. Two Kinds reach further
// than the scope:
//   - **AIFaces deletes every face with any data in the scope, with all it has
//     in the whole library**, from every source. Purging the faces of one
//     video deletes the people in it from all others.
//   - AITagApplications takes the tags themselves off, handmade ones too,
//     where nothing else put them.
type AIDataPurge struct {
	AIDataScope
	// WholeLibrary allows empty Kinds, meaning all; a scope without a
	// SourceKey, SourceRunID, Model or HostID; a HostType without a HostID;
	// and an extension's SourceKey without runs, see [Client.PurgeAIData]. **It deletes what was made by hand as well.**
	WholeLibrary bool `json:"-"`
	// DryRun only counts, whatever the scope. AIRuns comes out too low.
	DryRun bool `json:"dryRun"`
}

var errWideAIPurge = errors.New("cove: this would delete AI data across the whole library, handmade tags, segments, detections and faces included; name a source, run, model or item, or set WholeLibrary")

// PurgeAIData deletes AI data for good and returns how many of each kind, and
// of the finished AIRuns nothing is left of. For an extension's source
// ("ext:…") that has no runs, such as a misspelt one, **Cove takes the runs of
// all sources instead**: the client looks first, and refuses. Performers put on
// videos and images by a purged face stay there. The call is not held to the
// HTTP client's timeout: **stopped halfway, a purge stays half done.**
func (c *Client) PurgeAIData(ctx context.Context, p AIDataPurge) (map[AIDataKind]int, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if !p.DryRun && !p.WholeLibrary && !p.narrow() {
		return nil, errWideAIPurge
	}
	if !p.DryRun && !p.WholeLibrary && len(p.Kinds) == 0 {
		return nil, errors.New("cove: a purge needs its Kinds: with none it takes all, and faces and tags reach beyond the scope")
	}
	if !p.DryRun && !p.WholeLibrary && p.SourceRunID == "" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(p.SourceKey)), "ext:") {
		_, n, err := c.FindAIRuns(ctx, AIRunFilter{SourceKey: p.SourceKey}, 1, 1)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, fmt.Errorf("cove: %q has no AI runs, so Cove would delete those of every other source; check the name, name a SourceRunID, or set WholeLibrary", p.SourceKey)
		}
	}
	return c.purge(ctx, http.MethodPost, "/api/ai-data/purge", p)
}

// DeleteEmbeddings deletes the embeddings in s and returns how many. Kinds
// must be empty, and s has to name a source, run, model or item; for more,
// use [Client.PurgeAIData] with WholeLibrary and the kind AIEmbeddings. It is not
// held to the HTTP client's timeout.
func (c *Client) DeleteEmbeddings(ctx context.Context, s AIDataScope) (int, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	if !s.narrow() || len(s.Kinds) > 0 {
		return 0, errors.New("cove: deleting embeddings needs a source, run, model or item, and no Kinds")
	}
	n, err := c.purge(ctx, http.MethodDelete, "/api/embeddings", s)
	return n[AIEmbeddings], err
}

func (c *Client) purge(ctx context.Context, method, path string, body any) (map[AIDataKind]int, error) {
	var out struct {
		Removed map[AIDataKind]int `json:"removedCounts"`
	}
	err := c.do(context.WithValue(ctx, noTimeout{}, true), method, path, body, &out)
	return out.Removed, err
}
