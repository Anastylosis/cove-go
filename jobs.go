package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Job is a background task on the server.
type Job struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Description string `json:"description"`
	// Status is "pending", "running", "completed", "failed" or "cancelled".
	Status JobStatus `json:"status"`
	// Progress runs from 0 to 1.
	Progress float64 `json:"progress"`
	// SubTask is a human summary of the current step, or of the outcome.
	SubTask     string     `json:"subTask"`
	Summary     *string    `json:"summary"`
	Error       *string    `json:"error"`
	StartedAt   *time.Time `json:"startedAt"`
	CompletedAt *time.Time `json:"completedAt"`
	UpdatedAt   *time.Time `json:"updatedAt"`
	ETASeconds  *float64   `json:"etaSeconds"`
	// Units count what the job worked through, for jobs that report them.
	UnitsTotal     int `json:"unitsTotal"`
	UnitsCompleted int `json:"unitsCompleted"`
	UnitsSucceeded int `json:"unitsSucceeded"`
	UnitsFailed    int `json:"unitsFailed"`
	UnitsSkipped   int `json:"unitsSkipped"`
	// ResultURL points at what the job made, such as an export.
	ResultURL *string `json:"resultUrl"`
	// CanRetry, in [Client.JobHistory], says [Client.RetryJob] can run it
	// again.
	CanRetry bool `json:"canRetry"`
}

// JobStatus is where a job stands.
type JobStatus string

// Job statuses.
const (
	JobPending   JobStatus = "pending"
	JobRunning   JobStatus = "running"
	JobCompleted JobStatus = "completed"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
)

// Done reports whether the job has stopped, one way or another.
func (j *Job) Done() bool {
	switch j.Status {
	case JobCompleted, JobFailed, JobCancelled:
		return true
	}
	return false
}

// JobError is the error [Client.WaitJob] returns for a job that failed or was
// cancelled.
type JobError struct{ Job Job }

func (e *JobError) Error() string {
	msg := e.Job.SubTask
	if e.Job.Error != nil && *e.Job.Error != "" {
		msg = *e.Job.Error
	}
	return fmt.Sprintf("cove: job %s (%s) %s: %s", e.Job.ID, e.Job.Type, e.Job.Status, msg)
}

// GetJob returns one job, running or finished; a job Cove has forgotten gives
// [ErrNotFound].
func (c *Client) GetJob(ctx context.Context, id string) (*Job, error) {
	var j Job
	if err := c.do(ctx, http.MethodGet, "/api/jobs/"+url.PathEscape(id), nil, &j); err != nil {
		return nil, err
	}
	return &j, nil
}

// ErrJobLost says a job Cove was running is gone without a result, which
// happens when the server restarts.
var ErrJobLost = errors.New("cove: job lost, was the server restarted?")

// waitGrace is how long WaitJob rides out a server that does not answer.
const waitGrace = 2 * time.Minute

// WaitJob polls a job every poll (one second if not positive) until it stops;
// one that failed or was cancelled gives a [*JobError], and one that vanishes
// meanwhile [ErrJobLost]. Errors that [IsRetryable] accepts are ridden out for
// two minutes. Ending ctx stops the wait, not the job. An empty id, from a call
// that found nothing to do, is a completed job.
func (c *Client) WaitJob(ctx context.Context, id string, poll time.Duration) (*Job, error) {
	if id == "" {
		return &Job{Status: JobCompleted}, nil
	}
	if poll <= 0 {
		poll = time.Second
	}
	t := time.NewTicker(poll)
	defer t.Stop()
	var last *Job
	answered := time.Now()
	for {
		j, err := c.GetJob(ctx, id)
		switch {
		case err == nil:
			last, answered = j, time.Now()
		case ctx.Err() != nil:
			return last, ctx.Err()
		case last != nil && errors.Is(err, ErrNotFound):
			return last, fmt.Errorf("%w (%w)", ErrJobLost, err)
		case !IsRetryable(err) || time.Since(answered) > waitGrace:
			return last, err
		}
		if err == nil && j.Done() {
			if j.Status != JobCompleted {
				return j, &JobError{Job: *j}
			}
			return j, nil
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-t.C:
		}
	}
}

func (c *Client) startJob(ctx context.Context, path string, body any) (string, error) {
	var out struct {
		JobID string `json:"jobId"`
	}
	if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
		return "", err
	}
	return out.JobID, nil
}

// ScanOptions says what [Client.StartScan] scans and which fingerprints and
// images it generates.
type ScanOptions struct {
	// Paths are server paths, files or folders, inside the library: Cove
	// skips one outside it, or not there, without a word. One is required, or
	// WholeLibrary.
	Paths []string `json:"paths"`
	// WholeLibrary scans every library folder.
	WholeLibrary bool `json:"-"`
	// Rescan re-reads files Cove already knows.
	Rescan bool `json:"rescan,omitempty"`
	// Generators runs the generate step on what the scan found.
	Generators bool `json:"scanGenerators,omitempty"`

	GeneratePhashes      bool `json:"scanGeneratePhashes,omitempty"`
	GenerateMD5          bool `json:"scanGenerateMd5,omitempty"`
	GenerateCovers       bool `json:"scanGenerateCovers,omitempty"`
	GeneratePreviews     bool `json:"scanGeneratePreviews,omitempty"`
	GenerateSprites      bool `json:"scanGenerateSprites,omitempty"`
	GenerateVRStereo     bool `json:"scanGenerateVrStereo,omitempty"`
	GenerateThumbnails   bool `json:"scanGenerateThumbnails,omitempty"`
	GenerateImagePhashes bool `json:"scanGenerateImagePhashes,omitempty"`
	GenerateAudioPhashes bool `json:"scanGenerateAudioPhashes,omitempty"`
	GenerateTextPhashes  bool `json:"scanGenerateTextPhashes,omitempty"`
}

// StartScan starts a library scan and returns its job id. Cove defers files
// modified in the last few seconds ("unsettled"); scan them again later.
func (c *Client) StartScan(ctx context.Context, o ScanOptions) (string, error) {
	if (len(o.Paths) == 0) != o.WholeLibrary {
		return "", errors.New("cove: a scan needs paths or WholeLibrary, not both")
	}
	if o.WholeLibrary {
		o.Paths = nil // sent as null, which Cove reads as every library; [] scans nothing
	}
	if err := checkPaths(o.Paths); err != nil {
		return "", err
	}
	return c.startJob(ctx, "/api/metadata/scan", o)
}

// GenerateOptions picks what [Client.StartGenerate] makes, and for what.
// Every switch is sent, so an unset one is off (Cove's own default turns
// thumbnails on).
type GenerateOptions struct {
	// The scope: ids of each kind, or server paths. Ids limit their own kind
	// only, so without paths a switch needs ids of its kind (galleries have
	// none: they need paths); anything else would cover the whole library and
	// is refused.
	VideoIDs []int    `json:"videoIds,omitempty"`
	ImageIDs []int    `json:"imageIds,omitempty"`
	AudioIDs []int    `json:"audioIds,omitempty"`
	TextIDs  []int    `json:"textIds,omitempty"`
	Paths    []string `json:"paths,omitempty"`

	Thumbnails bool `json:"thumbnails"`
	Previews   bool `json:"previews"`
	Sprites    bool `json:"sprites"`
	// VRStereo makes, for VR videos, the two-eye cover and preview a headset
	// shows.
	VRStereo bool `json:"vrStereo"`
	// SegmentCovers makes a frame for each segment without a chosen cover,
	// for SegmentCoverKinds ("tag", "face", "" for none; nil: all but face).
	SegmentCovers     bool     `json:"segmentCovers"`
	SegmentCoverKinds []string `json:"segmentCoverKinds,omitempty"`
	Phashes           bool     `json:"phashes"`
	MD5               bool     `json:"md5"`
	ImageThumbnails   bool     `json:"imageThumbnails"`
	ImagePhashes      bool     `json:"imagePhashes"`
	GalleryThumbnails bool     `json:"galleryThumbnails"`
	AudioPhashes      bool     `json:"audioPhashes"`
	TextPhashes       bool     `json:"textPhashes"`
	// Overwrite regenerates what exists.
	Overwrite bool `json:"overwrite"`
}

// check refuses what would cover more than the scope: Cove limits each kind
// only by its own ids or by the paths.
func (o GenerateOptions) check() error {
	if len(o.VideoIDs)+len(o.ImageIDs)+len(o.AudioIDs)+len(o.TextIDs)+len(o.Paths) == 0 {
		return errors.New("cove: generate needs ids or paths; none would cover the whole library")
	}
	if len(o.Paths) > 0 {
		return checkPaths(o.Paths)
	}
	for _, k := range []struct {
		kind string
		on   bool
		ids  int
	}{
		{"video", o.Thumbnails || o.Previews || o.Sprites || o.VRStereo || o.SegmentCovers || o.Phashes || o.MD5, len(o.VideoIDs)},
		{"image", o.ImageThumbnails || o.ImagePhashes, len(o.ImageIDs)},
		{"audio", o.AudioPhashes, len(o.AudioIDs)},
		{"text", o.TextPhashes, len(o.TextIDs)},
		{"gallery (which only paths limit)", o.GalleryThumbnails, 0},
	} {
		if k.on && k.ids == 0 {
			return fmt.Errorf("cove: generate has a switch on for every %s: name the ones meant, or paths", k.kind)
		}
	}
	return nil
}

// checkPaths refuses a blank path or the root, which Cove drops: a list left
// empty covers the whole library.
func checkPaths(paths []string) error {
	for _, p := range paths {
		if strings.TrimFunc(p, func(r rune) bool { return r == '/' || r == '\\' || unicode.IsSpace(r) }) == "" {
			return fmt.Errorf("cove: path %q would cover the whole library", p)
		}
	}
	return nil
}

// StartGenerate generates fingerprints or images for the given scope and
// returns the job id.
func (c *Client) StartGenerate(ctx context.Context, o GenerateOptions) (string, error) {
	if err := o.check(); err != nil {
		return "", err
	}
	return c.startJob(ctx, "/api/metadata/generate", o)
}

// StartMissingVideoPhashes computes the phash of every video that has none and
// returns the job id; the job ends at once when nothing is missing.
func (c *Client) StartMissingVideoPhashes(ctx context.Context) (string, error) {
	return c.startJob(ctx, "/api/jobs/generate-video-phashes", nil)
}

// IdentifyOptions drives [Client.StartIdentify]. Cove matches the videos
// against its configured metadata servers (see [Client.MetadataServers]) and
// writes what it finds. A nil pointer keeps Cove's default.
type IdentifyOptions struct {
	// VideoIDs are required: Cove identifies the whole library when it gets
	// none.
	VideoIDs []int `json:"videoIds"`
	// Sources are metadata server endpoints, as in [MetadataServer.Endpoint];
	// empty means all of them. Cove skips a source it is not configured
	// for without an error, so [Client.StartIdentify] refuses one.
	Sources       []string `json:"sources,omitempty"`
	SetCoverImage *bool    `json:"setCoverImage,omitempty"`
	SetTags       *bool    `json:"setTags,omitempty"`
	SetPerformers *bool    `json:"setPerformers,omitempty"`
	SetStudio     *bool    `json:"setStudio,omitempty"`
	// The Create… switches say whether to create what the library lacks.
	CreateTags       *bool `json:"createTags,omitempty"`
	CreatePerformers *bool `json:"createPerformers,omitempty"`
	CreateStudios    *bool `json:"createStudios,omitempty"`
	MarkOrganized    *bool `json:"markOrganized,omitempty"`
	// SkipMultipleMatches leaves a video with several passing candidates
	// alone (Cove's default) rather than taking the best.
	SkipMultipleMatches      *bool `json:"skipMultipleMatches,omitempty"`
	SkipSingleNamePerformers *bool `json:"skipSingleNamePerformers,omitempty"`
	// FieldStrategies maps a field to how it is written; unnamed fields
	// merge.
	FieldStrategies MetadataStrategies `json:"fieldStrategies"`
	// PerformerGenders keeps only performers of these genders, as for
	// [VideoImport].
	PerformerGenders []string `json:"performerGenders,omitzero"`
	// MinConfidence is the percentage a candidate must reach to be applied;
	// nil uses Cove's setting.
	MinConfidence *int `json:"minConfidence,omitempty"`
	// DryRun scores and records what would be applied without changing a
	// video.
	DryRun bool `json:"dryRun,omitempty"`
}

// StartIdentify starts an identify job for the videos and returns its id.
// The job completes whether or not it identified anything: read
// [Job.SubTask] or [Job.UnitsSucceeded].
func (c *Client) StartIdentify(ctx context.Context, o IdentifyOptions) (string, error) {
	if len(o.VideoIDs) == 0 {
		return "", errors.New("cove: identify needs video ids; none would cover the whole library")
	}
	if len(o.Sources) > 0 {
		servers, err := c.MetadataServers(ctx)
		if err != nil {
			return "", err
		}
		for _, src := range o.Sources {
			if !slices.ContainsFunc(servers, func(m MetadataServer) bool { return m.Endpoint == src }) {
				return "", fmt.Errorf("cove: identify source %q is not a metadata server Cove is configured with", src)
			}
		}
	}
	return c.startJob(ctx, "/api/metadata/identify", o)
}
