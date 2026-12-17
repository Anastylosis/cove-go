package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"
)

// Job is a background task on the server.
type Job struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Description string `json:"description"`
	// Status is "pending", "running", "completed", "failed" or "cancelled".
	Status string `json:"status"`
	// Progress runs from 0 to 1.
	Progress float64 `json:"progress"`
	// SubTask is a human summary of the current step, or of the outcome.
	SubTask     string  `json:"subTask"`
	Error       *string `json:"error"`
	StartedAt   *string `json:"startedAt"`
	CompletedAt *string `json:"completedAt"`
	// Units count what the job worked through, for jobs that report them.
	UnitsTotal     int `json:"unitsTotal"`
	UnitsSucceeded int `json:"unitsSucceeded"`
	UnitsFailed    int `json:"unitsFailed"`
	UnitsSkipped   int `json:"unitsSkipped"`
}

// Done reports whether the job has stopped, one way or another.
func (j *Job) Done() bool {
	switch j.Status {
	case "completed", "failed", "cancelled":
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

// Job returns one job, running or finished; a job Cove has forgotten gives
// [ErrNotFound].
func (c *Client) Job(ctx context.Context, id string) (*Job, error) {
	var j Job
	if err := c.do(ctx, http.MethodGet, "/api/jobs/"+url.PathEscape(id), nil, &j); err != nil {
		return nil, err
	}
	return &j, nil
}

// WaitJob polls a job every poll (one second if poll is not positive) until it
// stops, and returns it. A job that failed or was cancelled comes back with a
// [*JobError]. Cancelling ctx stops the wait, not the job. An empty id (Cove
// started nothing) returns at once.
func (c *Client) WaitJob(ctx context.Context, id string, poll time.Duration) (*Job, error) {
	if id == "" {
		return &Job{Status: "completed"}, nil
	}
	if poll <= 0 {
		poll = time.Second
	}
	t := time.NewTicker(poll)
	defer t.Stop()
	for {
		j, err := c.Job(ctx, id)
		if err != nil {
			return nil, err
		}
		if j.Done() {
			if j.Status != "completed" {
				return j, &JobError{Job: *j}
			}
			return j, nil
		}
		select {
		case <-ctx.Done():
			return j, ctx.Err()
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
	// Paths are server paths, files or folders. Required: Cove scans the
	// whole library when it gets none.
	Paths []string `json:"paths"`
	// Rescan re-reads files Cove already knows.
	Rescan bool `json:"rescan,omitempty"`

	GeneratePhashes bool `json:"scanGeneratePhashes"`
	GenerateMD5     bool `json:"scanGenerateMd5"`
	GenerateCovers  bool `json:"scanGenerateCovers"`
}

// StartScan starts a library scan and returns its job id. Cove defers files
// modified in the last few seconds ("unsettled"); scan them again later.
func (c *Client) StartScan(ctx context.Context, o ScanOptions) (string, error) {
	if len(o.Paths) == 0 {
		return "", errors.New("cove: a scan needs paths; none would scan the whole library")
	}
	return c.startJob(ctx, "/api/metadata/scan", o)
}

// GenerateOptions picks what [Client.StartGenerate] makes for the videos.
type GenerateOptions struct {
	// VideoIDs are required: Cove generates for the whole library when it
	// gets none.
	VideoIDs   []int `json:"videoIds"`
	Phashes    bool  `json:"phashes"`
	MD5        bool  `json:"md5"`
	Thumbnails bool  `json:"thumbnails"`
	// Overwrite regenerates what exists.
	Overwrite bool `json:"overwrite"`
}

// StartGenerate generates fingerprints or images for the given videos and
// returns the job id.
func (c *Client) StartGenerate(ctx context.Context, o GenerateOptions) (string, error) {
	if len(o.VideoIDs) == 0 {
		return "", errors.New("cove: generate needs video ids; none would cover the whole library")
	}
	return c.startJob(ctx, "/api/metadata/generate", o)
}

// StartMissingPhashes computes the phash of every video that has none and
// returns the job id; the job ends at once when nothing is missing.
func (c *Client) StartMissingPhashes(ctx context.Context) (string, error) {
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
	MarkOrganized *bool    `json:"markOrganized,omitempty"`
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
