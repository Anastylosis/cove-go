package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Jobs returns the jobs Cove has now, queued or running; finished ones are in
// [Client.JobHistory].
func (c *Client) Jobs(ctx context.Context) ([]Job, error) {
	var out []Job
	return out, c.do(ctx, http.MethodGet, "/api/jobs", nil, &out)
}

// JobHistory returns the last 100 finished jobs, newest first.
func (c *Client) JobHistory(ctx context.Context) ([]Job, error) {
	var out []Job
	return out, c.do(ctx, http.MethodGet, "/api/jobs/history", nil, &out)
}

// CancelJob stops a queued or running job; one Cove does not have gives
// [ErrNotFound].
func (c *Client) CancelJob(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/jobs/"+url.PathEscape(id), nil, nil)
}

// MoveJob moves a queued job to just before beforeID in the queue, or to its
// end when beforeID is empty or no longer queued.
func (c *Client) MoveJob(ctx context.Context, id, beforeID string) error {
	return c.do(ctx, http.MethodPut, "/api/jobs/"+url.PathEscape(id)+"/reorder", map[string]any{"beforeJobId": nullable(beforeID)}, nil)
}

// JobRequest is the API request that started a job.
type JobRequest struct {
	Method string  `json:"method"`
	Path   string  `json:"path"`
	Body   *string `json:"body"`
}

// JobRequest returns the request that started a job, so it can be sent
// again; a job Cove did not record gives [ErrNotFound].
func (c *Client) JobRequest(ctx context.Context, id string) (*JobRequest, error) {
	var out JobRequest
	if err := c.do(ctx, http.MethodGet, "/api/jobs/"+url.PathEscape(id)+"/retry-request", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RetryJob sends again the request that started a job, as Cove's retry does,
// and returns the new job's id.
func (c *Client) RetryJob(ctx context.Context, id string) (string, error) {
	r, err := c.JobRequest(ctx, id)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(r.Path, "/api/") {
		return "", fmt.Errorf("cove: job %s was started by %q, not an API request", id, r.Path)
	}
	var body []byte
	ct := ""
	if r.Body != nil && *r.Body != "" {
		body, ct = []byte(*r.Body), "application/json"
	}
	var out struct {
		JobID string `json:"jobId"`
	}
	if err := c.doBody(ctx, r.Method, r.Path, ct, body, &out); err != nil {
		return "", err
	}
	return out.JobID, nil
}

// StartBackup backs the database up in a background job and returns its id;
// [Client.Backup] does it while you wait.
func (c *Client) StartBackup(ctx context.Context) (string, error) {
	return c.startJob(ctx, "/api/jobs/backup", nil)
}

// LatestBackup returns the server path of the newest database backup; none
// gives [ErrNotFound].
func (c *Client) LatestBackup(ctx context.Context) (string, error) {
	return c.path(ctx, "/api/jobs/backup/latest")
}

// BackupConfig saves Cove's configuration to a file on the server and says
// where. A server that has never saved one gives [ErrNotFound].
func (c *Client) BackupConfig(ctx context.Context) (*BackupInfo, error) {
	var out BackupInfo
	if err := c.do(ctx, http.MethodPost, "/api/database/config/backup", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// LatestConfigBackup returns the server path of the newest configuration
// backup; none gives [ErrNotFound].
func (c *Client) LatestConfigBackup(ctx context.Context) (string, error) {
	p, err := c.path(ctx, "/api/database/config/latest-backup")
	if err == nil && p == "" {
		return "", fmt.Errorf("cove: configuration backup: %w", ErrNotFound)
	}
	return p, err
}

func (c *Client) path(ctx context.Context, p string) (string, error) {
	var out struct {
		Path string `json:"path"`
	}
	return out.Path, c.do(ctx, http.MethodGet, p, nil, &out)
}

// StartOptimize vacuums and re-analyses the database in a background job
// and returns its id (the running one's, if one is running).
func (c *Client) StartOptimize(ctx context.Context) (string, error) {
	return c.startJob(ctx, "/api/database/optimize", nil)
}

// StartGenerateThumbnails makes the thumbnails missing across the library
// and returns the job id.
func (c *Client) StartGenerateThumbnails(ctx context.Context) (string, error) {
	return c.startJob(ctx, "/api/jobs/generate-thumbnails", nil)
}

// StartMissingImagePhashes computes the phash of every image that has none
// and returns the job id.
func (c *Client) StartMissingImagePhashes(ctx context.Context) (string, error) {
	return c.startJob(ctx, "/api/jobs/generate-image-phashes", nil)
}

// CleanOptions says what [Client.StartClean] checks.
type CleanOptions struct {
	// Paths limits the clean to server paths. One is required, or
	// WholeLibrary.
	Paths []string `json:"paths,omitempty"`
	// WholeLibrary cleans every library, also one whose disk is not there now.
	WholeLibrary bool `json:"-"`
	// DryRun reports what would go without removing anything.
	DryRun bool `json:"dryRun,omitempty"`
}

// StartClean removes from the library the files no longer on disk, and the
// entities left with none, in a background job, and returns its id.
func (c *Client) StartClean(ctx context.Context, o CleanOptions) (string, error) {
	if (len(o.Paths) == 0) != o.WholeLibrary {
		return "", errors.New("cove: a clean needs paths or WholeLibrary, not both")
	}
	if err := checkPaths(o.Paths); err != nil {
		return "", err
	}
	return c.startJob(ctx, "/api/metadata/clean", o)
}

// StartCleanGenerated removes generated files (previews, sprites, …) that
// belong to nothing any more, and returns the job id.
func (c *Client) StartCleanGenerated(ctx context.Context) (string, error) {
	return c.startJob(ctx, "/api/metadata/clean-generated", nil)
}

// ExportOptions says what [Client.StartExport] leaves out; the zero value
// exports everything, as Cove does by default.
type ExportOptions struct {
	SkipVideos     bool
	SkipPerformers bool
	SkipStudios    bool
	SkipTags       bool
	SkipGalleries  bool
	SkipGroups     bool
}

// MarshalJSON sends Cove's include… switches, which default to true there.
func (o ExportOptions) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]bool{
		"includeVideos": !o.SkipVideos, "includePerformers": !o.SkipPerformers,
		"includeStudios": !o.SkipStudios, "includeTags": !o.SkipTags,
		"includeGalleries": !o.SkipGalleries, "includeGroups": !o.SkipGroups,
	})
}

// StartExport writes the library's metadata to a JSON file in export/ under
// Cove's generated folder, in a background job, and returns its id.
func (c *Client) StartExport(ctx context.Context, o ExportOptions) (string, error) {
	return c.startJob(ctx, "/api/metadata/export", o)
}

// ImportOptions say what [Client.StartImport] reads.
type ImportOptions struct {
	Path string // an export file on the server
	// Overwrite gives entities that exist the file's values; otherwise they
	// are kept as they are.
	Overwrite bool
}

// StartImport reads an export file into the library in a background job and
// returns its id.
func (c *Client) StartImport(ctx context.Context, o ImportOptions) (string, error) {
	if strings.TrimSpace(o.Path) == "" {
		return "", errors.New("cove: an import needs a file path")
	}
	return c.startJob(ctx, "/api/metadata/import", map[string]any{"filePath": o.Path, "duplicateHandling": o.Overwrite})
}

// StartFingerprintSync copies phashes, and only those, from another server
// onto the files with the same oshash, replacing the ones they have, in a
// background job, and returns its id. It asks for "findVideos" by GraphQL, which
// a stock Stash does not answer (its scenes are under "findScenes").
func (c *Client) StartFingerprintSync(ctx context.Context, sourceURL, apiKey string) (string, error) {
	if strings.TrimSpace(sourceURL) == "" {
		return "", errors.New("cove: a fingerprint sync needs a source; Cove would send the key to localhost:3000")
	}
	c.remember(apiKey)
	return c.startJob(ctx, "/api/metadata/sync-fingerprints", map[string]any{"sourceUrl": sourceURL, "apiKey": nullable(apiKey)})
}

// WorkCount is how much of one kind of generation is missing.
type WorkCount struct {
	Missing      int   `json:"missing"`
	Total        int   `json:"total"`
	MissingBytes int64 `json:"missingBytes"`
	TotalBytes   int64 `json:"totalBytes"`
	// Estimated says the counts come from a sample, not every item.
	Estimated bool `json:"estimated"`
}

// SegmentCoverCount is how many segment covers of one kind are missing.
type SegmentCoverCount struct {
	Kind      string `json:"kind"`
	Missing   int    `json:"missing"`
	Total     int    `json:"total"`
	Estimated bool   `json:"estimated"`
}

// GenerateEstimate says how much generation is missing, for each kind of
// output, over the media the options' scope reaches; the switches do not
// narrow it. A kind of media the scope does not reach is nil.
type GenerateEstimate struct {
	Thumbnails        *WorkCount          `json:"thumbnails"`
	Previews          *WorkCount          `json:"previews"`
	Sprites           *WorkCount          `json:"sprites"`
	VRStereo          *WorkCount          `json:"vrStereo"`
	SegmentCovers     []SegmentCoverCount `json:"segmentCovers"`
	Phashes           *WorkCount          `json:"phashes"`
	MD5               *WorkCount          `json:"md5"`
	ImageThumbnails   *WorkCount          `json:"imageThumbnails"`
	ImagePhashes      *WorkCount          `json:"imagePhashes"`
	GalleryThumbnails *WorkCount          `json:"galleryThumbnails"`
	AudioPhashes      *WorkCount          `json:"audioPhashes"`
	TextPhashes       *WorkCount          `json:"textPhashes"`
}

// EstimateGenerate says how much is missing in o's scope, without making
// anything. An unscoped o estimates for the whole library.
func (c *Client) EstimateGenerate(ctx context.Context, o GenerateOptions) (*GenerateEstimate, error) {
	if err := checkPaths(o.Paths); err != nil {
		return nil, err
	}
	var out GenerateEstimate
	if err := c.do(ctx, http.MethodPost, "/api/metadata/generate/estimate", o, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PathsCaseSensitive reports whether Cove's file system tells paths apart by
// case, so a caller knows how to compare the paths it reads.
func (c *Client) PathsCaseSensitive(ctx context.Context) (bool, error) {
	var out struct {
		CaseSensitive bool `json:"caseSensitive"`
	}
	return out.CaseSensitive, c.do(ctx, http.MethodGet, "/api/metadata/filesystem-policy", nil, &out)
}

// SetFingerprints stores fingerprints for a file, replacing those of the
// same types, and returns how many it stored.
func (c *Client) SetFingerprints(ctx context.Context, fileID int, fps []Fingerprint) (int, error) {
	if len(fps) == 0 {
		return 0, errors.New("cove: no fingerprints to set")
	}
	var out struct {
		Updated int `json:"updated"`
	}
	return out.Updated, c.do(ctx, http.MethodPost, "/api/files/fingerprints", map[string]any{"fileId": fileID, "fingerprints": fps}, &out)
}
