package cove

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// FileHealthCheck is a check File Health can run.
type FileHealthCheck struct {
	ID             string   `json:"id"`
	DisplayName    string   `json:"displayName"`
	Description    string   `json:"description"`
	EntityKinds    []string `json:"entityKinds"`
	SupportedFixes []FixID  `json:"supportedFixes"`
}

// Fixes Cove 1.9.0 has, for [Client.FixFileHealthIssues].
const (
	FixReprobe          FixID = "re-probe"        // read the file again
	FixRescan           FixID = "rescan-library"  // look for the file in the library
	FixRelink           FixID = "relink-manually" // needs a path; see [Client.RelinkFileHealthIssue]
	FixRemoveRecord     FixID = "remove-record"   // delete the record from the library
	FixRegenerateAssets FixID = "regenerate-assets"
	FixIgnore           FixID = "ignore"
)

// FixID names a [FileHealthFix].
type FixID string

// FileHealthFix is something File Health can do about an issue.
type FileHealthFix struct {
	ID                 FixID  `json:"id"`
	DisplayName        string `json:"displayName"`
	Description        string `json:"description"`
	Destructive        bool   `json:"destructive"`
	RunsInBackground   bool   `json:"runsInBackground"`
	RequiredPermission string `json:"requiredPermission"`
	RequiresInput      bool   `json:"requiresInput"`
}

// FileHealthCatalog is the checks File Health can run and the fixes it can
// make.
type FileHealthCatalog struct {
	Checks []FileHealthCheck `json:"checks"`
	Fixes  []FileHealthFix   `json:"fixes"`
}

// FileHealthChecks returns what File Health can do.
func (c *Client) FileHealthChecks(ctx context.Context) (*FileHealthCatalog, error) {
	return itemCall[FileHealthCatalog](ctx, c, http.MethodGet, "/api/file-health/checks", nil)
}

// FileHealthSetting says whether a check is on.
type FileHealthSetting struct {
	CheckID      string     `json:"checkId"`
	Enabled      bool       `json:"enabled"`
	ShowOnVideos bool       `json:"showOnVideos"`
	EnabledAt    *time.Time `json:"enabledAt"` // when it was last turned back on
}

// FileHealthSettingUpdate changes one check's settings; nil leaves a field.
type FileHealthSettingUpdate struct {
	CheckID      string `json:"checkId"`
	Enabled      *bool  `json:"enabled,omitempty"`
	ShowOnVideos *bool  `json:"showOnVideos,omitempty"`
}

type fileHealthSettings struct {
	Checks []FileHealthSetting `json:"checks"`
}

// FileHealthSettings returns each check's settings.
func (c *Client) FileHealthSettings(ctx context.Context) ([]FileHealthSetting, error) {
	var out fileHealthSettings
	err := c.do(ctx, http.MethodGet, "/api/file-health/settings", nil, &out)
	return out.Checks, err
}

// UpdateFileHealthSettings changes the listed checks, leaves the others, and
// returns them all.
func (c *Client) UpdateFileHealthSettings(ctx context.Context, checks ...FileHealthSettingUpdate) ([]FileHealthSetting, error) {
	if len(checks) == 0 {
		return nil, errors.New("cove: no file health settings to change")
	}
	var out fileHealthSettings
	err := c.do(ctx, http.MethodPut, "/api/file-health/settings", map[string]any{"checks": checks}, &out)
	return out.Checks, err
}

// Options of the unreadable-media check, for [FileHealthOptions].
const (
	// HealthProbeMode is "openIssuesOnly" unless set to [HealthProbeAll].
	HealthProbeMode = "probeMode"
	HealthProbeAll  = "full"
	// HealthReprobeUnchanged, "true", reads again the files read before.
	HealthReprobeUnchanged = "reprobeUnchanged"
	// HealthProbeKinds is a list such as "video,audio,image".
	HealthProbeKinds = "probeKinds"
)

// FileHealthOptions narrow a run; the zero value runs every enabled check
// over the whole library. **It does not look for new unreadable media**, only
// again at the known: that takes [HealthProbeMode] set to [HealthProbeAll].
type FileHealthOptions struct {
	CheckIDs []string          `json:"checkIds,omitempty"`
	Paths    []string          `json:"includePaths,omitempty"` // server folders
	Options  map[string]string `json:"options,omitempty"`      // see the Health… constants
}

// FileHealthRun is one run of the checks. Status is "pending", "running",
// "completed", "failed", "cancelled" or "interrupted".
type FileHealthRun struct {
	ID          string               `json:"id"`
	JobID       *string              `json:"jobId"`
	Status      string               `json:"status"`
	Error       *string              `json:"error"`
	CheckIDs    []string             `json:"checkIds"`
	Paths       []string             `json:"includePaths"`
	Options     map[string]string    `json:"options"`
	CreatedAt   time.Time            `json:"createdAt"`
	StartedAt   *time.Time           `json:"startedAt"`
	CompletedAt *time.Time           `json:"completedAt"`
	Checks      []FileHealthRunCheck `json:"checks"`
}

// FileHealthRunCheck is how one check did in a run.
type FileHealthRunCheck struct {
	CheckID      string     `json:"checkId"`
	Status       string     `json:"status"`
	Error        *string    `json:"error"`
	Scanned      int        `json:"scanned"`
	New          int        `json:"newCount"`
	StillPresent int        `json:"stillPresentCount"`
	Resolved     int        `json:"resolvedCount"`
	StartedAt    *time.Time `json:"startedAt"`
	CompletedAt  *time.Time `json:"completedAt"`
}

// FileHealthStarted names what [Client.StartFileHealth] started.
type FileHealthStarted struct {
	RunID string `json:"runId"` // for [Client.GetFileHealthRun]
	JobID string `json:"jobId"` // for [Client.WaitJob]
}

// StartFileHealth runs the checks in a background job. A run already going
// gives [ErrConflict].
func (c *Client) StartFileHealth(ctx context.Context, o FileHealthOptions) (*FileHealthStarted, error) {
	if err := checkPaths(o.Paths); err != nil {
		return nil, err
	}
	return itemCall[FileHealthStarted](ctx, c, http.MethodPost, "/api/file-health/runs", o)
}

// FileHealthRuns returns the latest runs, newest first, at most limit (1 to
// 100; Cove's default, 10, when not positive).
func (c *Client) FileHealthRuns(ctx context.Context, limit int) ([]FileHealthRun, error) {
	v := url.Values{}
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	var out []FileHealthRun
	return out, c.do(ctx, http.MethodGet, withQuery("/api/file-health/runs", v), nil, &out)
}

// GetFileHealthRun returns one run; a missing one gives [ErrNotFound].
func (c *Client) GetFileHealthRun(ctx context.Context, runID string) (*FileHealthRun, error) {
	return itemCall[FileHealthRun](ctx, c, http.MethodGet, "/api/file-health/runs/"+url.PathEscape(runID), nil)
}

// DeleteFileHealthRun deletes a run's record, stopping it if it is going.
// The issues it found stay.
func (c *Client) DeleteFileHealthRun(ctx context.Context, runID string) error {
	return c.do(ctx, http.MethodDelete, "/api/file-health/runs/"+url.PathEscape(runID), nil, nil)
}

// FileHealthIssue is a problem with a file or record.
type FileHealthIssue struct {
	ID          int64              `json:"id"`
	CheckID     string             `json:"checkId"`
	EntityKind  string             `json:"entityKind"` // a [Kind], "file", "library-path" or "unimported"
	EntityID    int                `json:"entityId"`
	FileID      *int               `json:"fileId"`
	EntityTitle *string            `json:"entityTitle"`
	Code        string             `json:"code"`
	Path        *string            `json:"path"`
	Detail      *string            `json:"detail"`
	Data        *string            `json:"data"` // the check's own JSON
	Fixes       []FixID            `json:"applicableFixes"`
	Status      IssueStatus        `json:"status"` // open, ignored or resolved
	Resolution  *string            `json:"resolvedReason"`
	FirstSeenAt time.Time          `json:"firstSeenAt"`
	LastSeenAt  time.Time          `json:"lastSeenAt"`
	ResolvedAt  *time.Time         `json:"resolvedAt"`
	IgnoredAt   *time.Time         `json:"ignoredAt"`
	LastFix     *FileHealthLastFix `json:"lastFix"`
	Stale       bool               `json:"stale"`
}

// FileHealthLastFix is how the last fix of an issue went.
type FileHealthLastFix struct {
	FixID  FixID      `json:"fixId"`
	Status string     `json:"status"` // queued, processing, succeeded or failed
	Error  *string    `json:"error"`
	At     *time.Time `json:"at"`
	JobID  *string    `json:"jobId"`
}

// Issue statuses, for [FileHealthFilter].
const (
	IssueOpen     IssueStatus = "open"
	IssueIgnored  IssueStatus = "ignored"
	IssueResolved IssueStatus = "resolved"
)

// IssueStatus is where a [FileHealthIssue] stands.
type IssueStatus string

// FileHealthFilter picks issues. The zero value matches the open issues of
// enabled checks.
type FileHealthFilter struct {
	CheckID    string      `json:"checkId,omitempty"`
	Status     IssueStatus `json:"status,omitempty"`
	Code       string      `json:"code,omitempty"`
	EntityKind string      `json:"entityKind,omitempty"`
	EntityID   int         `json:"entityId,omitempty"`
	Query      string      `json:"query,omitempty"` // in the path and other text
	Fixable    *bool       `json:"fixable,omitempty"`
	FixID      FixID       `json:"fixId,omitempty"` // that this fix applies to
	FixFailed  *bool       `json:"fixFailed,omitempty"`
	// IncludeDisabled adds the issues of checks that are off.
	IncludeDisabled bool `json:"includeDisabledChecks,omitempty"`
}

func (f FileHealthFilter) query() url.Values {
	v := url.Values{}
	for k, s := range map[string]string{"checkId": f.CheckID, "status": string(f.Status), "code": f.Code, "entityKind": f.EntityKind, "q": f.Query, "fixId": string(f.FixID)} {
		if s != "" {
			v.Set(k, s)
		}
	}
	for k, b := range map[string]*bool{"fixable": f.Fixable, "fixFailed": f.FixFailed} {
		if b != nil {
			v.Set(k, strconv.FormatBool(*b))
		}
	}
	if f.EntityID > 0 {
		v.Set("entityId", strconv.Itoa(f.EntityID))
	}
	if f.IncludeDisabled {
		v.Set("includeDisabled", "true")
	}
	return v
}

// FileHealthIssues returns one page (at most 200) of the
// issues matching f, last seen first, and the total. Sort may be
// "firstSeen", "path" (last seen first again for a user who may not read
// files) or "code" instead; Cove takes no Desc here, and Query belongs in f.
func (c *Client) FileHealthIssues(ctx context.Context, f FileHealthFilter, o ListOptions) ([]FileHealthIssue, int, error) {
	paged, err := o.values(listRules{max: 200, noDesc: true, noQuery: true})
	if err != nil {
		return nil, 0, err
	}
	if !slices.Contains([]string{"", "lastSeen", "firstSeen", "path", "code"}, o.Sort) {
		return nil, 0, fmt.Errorf("cove: unknown file health order %q", o.Sort)
	}
	v := f.query()
	maps.Copy(v, paged)
	var p page[FileHealthIssue]
	if err := c.do(ctx, http.MethodGet, withQuery("/api/file-health/issues", v), nil, &p); err != nil {
		return nil, 0, err
	}
	return p.Items, p.TotalCount, nil
}

// EntityFileHealth returns the issues of one entity that are not resolved,
// from the checks that are on (and, for a video, shown on videos).
func (c *Client) EntityFileHealth(ctx context.Context, kind Kind, id int) ([]FileHealthIssue, error) {
	var out []FileHealthIssue
	return out, c.do(ctx, http.MethodGet, fmt.Sprintf("/api/file-health/entities/%s/%d/issues", kind, id), nil, &out)
}

// FileHealthSummary counts the issues there are.
type FileHealthSummary struct {
	Open      int                      `json:"open"`
	Ignored   int                      `json:"ignored"`
	FixFailed int                      `json:"fixFailed"`
	Checks    []FileHealthCheckSummary `json:"checks"`
	LastRun   *FileHealthRun           `json:"lastRun"`
	ActiveRun *FileHealthRun           `json:"activeRun"`
}

// FileHealthCheckSummary counts one check's issues.
type FileHealthCheckSummary struct {
	CheckID       string                   `json:"checkId"`
	Open          int                      `json:"open"`
	Ignored       int                      `json:"ignored"`
	FixFailed     int                      `json:"fixFailed"`
	OpenByCode    map[string]int           `json:"openByCode"`
	Enabled       bool                     `json:"enabled"`
	ShowOnVideos  bool                     `json:"showOnVideos"`
	LastCheckedAt *time.Time               `json:"lastCheckedAt"` // over the whole library
	Coverage      *FileHealthCheckCoverage `json:"coverage"`
}

// FileHealthCheckCoverage is how much of the library a check has read.
type FileHealthCheckCoverage struct {
	Checked   int                  `json:"checked"`
	Total     int                  `json:"total"`
	CountedAt *time.Time           `json:"countedAt"`
	Kinds     []FileHealthCoverage `json:"kinds"`
}

// FileHealthCoverage is how much of one kind of file a check has read.
type FileHealthCoverage struct {
	Kind    string `json:"kind"`
	Checked int    `json:"checked"`
	Total   int    `json:"total"`
	// ProbePace and SkipPace are how fast files were read and passed over.
	ProbePace *FileHealthPace `json:"probePace"`
	SkipPace  *FileHealthPace `json:"skipPace"`
}

// FileHealthPace is a measured speed.
type FileHealthPace struct {
	SecondsPerFile float64 `json:"secondsPerFile"`
	Files          int     `json:"files"`
}

// FileHealthSummary returns the counts of issues by check, and the runs.
func (c *Client) FileHealthSummary(ctx context.Context) (*FileHealthSummary, error) {
	return itemCall[FileHealthSummary](ctx, c, http.MethodGet, "/api/file-health/issues/summary", nil)
}

// FileHealthDiagnostics is a report on one problem file, for Cove's
// developers.
type FileHealthDiagnostics struct {
	Report   map[string]any `json:"report"`
	Markdown string         `json:"markdown"` // the same report to read
}

// DiagnoseFileHealthIssue has Cove read the file again and report on it.
// Names and paths are left out unless includeNames is set.
func (c *Client) DiagnoseFileHealthIssue(ctx context.Context, issueID int64, includeNames bool) (*FileHealthDiagnostics, error) {
	path := issuePath(issueID, "diagnostics")
	if includeNames {
		path += "?includeNames=true"
	}
	return itemCall[FileHealthDiagnostics](ctx, c, http.MethodGet, path, nil)
}

// IgnoreFileHealthIssue sets an issue aside; a resolved one gives
// [ErrConflict].
func (c *Client) IgnoreFileHealthIssue(ctx context.Context, issueID int64) error {
	return c.do(ctx, http.MethodPost, issuePath(issueID, "ignore"), nil, nil)
}

// RestoreFileHealthIssue opens an ignored issue again; one not ignored gives
// [ErrConflict].
func (c *Client) RestoreFileHealthIssue(ctx context.Context, issueID int64) error {
	return c.do(ctx, http.MethodDelete, issuePath(issueID, "ignore"), nil, nil)
}

func issuePath(id int64, rest string) string {
	return fmt.Sprintf("/api/file-health/issues/%d/%s", id, rest)
}

// FileHealthFixResult is what a fix did, or queued in JobID. An issue it
// failed on is in neither Applied nor Skipped: its LastFix says why.
type FileHealthFixResult struct {
	Queued  int              `json:"queued"`
	Applied int              `json:"applied"`
	Skipped []FileHealthSkip `json:"skipped"`
	JobID   *string          `json:"jobId"`
}

// FileHealthSkip is an issue a fix left alone.
type FileHealthSkip struct {
	IssueID int64  `json:"issueId"`
	Reason  string `json:"reason"`
}

// RelinkFileHealthIssue points the record of a missing file at newPath, a
// server path in the library holding the same content.
func (c *Client) RelinkFileHealthIssue(ctx context.Context, issueID int64, newPath string) (*FileHealthFixResult, error) {
	if strings.TrimSpace(newPath) == "" {
		return nil, errors.New("cove: relinking needs a path")
	}
	return itemCall[FileHealthFixResult](ctx, c, http.MethodPost, issuePath(issueID, "relink"), map[string]string{"newPath": newPath})
}

// FixFileHealthIssues applies a fix, such as [FixReprobe], to the listed
// issues. [FixRemoveRecord] deletes their records from the library, those of
// ignored issues too. It takes at most 50,000 issues.
func (c *Client) FixFileHealthIssues(ctx context.Context, fixID FixID, issueIDs ...int64) (*FileHealthFixResult, error) {
	if len(issueIDs) == 0 {
		return nil, errors.New("cove: a fix needs issues")
	}
	if len(issueIDs) > 50000 {
		return nil, errors.New("cove: a fix takes at most 50,000 issues, and Cove drops the rest")
	}
	return c.fixFileHealth(ctx, fixID, map[string]any{"issueIds": issueIDs})
}

// FixAllFileHealthIssues applies a fix to every issue matching f, whose zero
// value is all open ones. For [FixRemoveRecord], which would then delete every
// record with a problem, f must name a check, a code, a kind, an entity or a
// text to look for. One call takes at most 50,000 issues: repeat it until nothing
// is applied or queued.
func (c *Client) FixAllFileHealthIssues(ctx context.Context, fixID FixID, f FileHealthFilter) (*FileHealthFixResult, error) {
	// Cove drops blank criteria.
	if strings.EqualFold(strings.TrimSpace(string(fixID)), string(FixRemoveRecord)) && f.EntityID <= 0 && strings.TrimSpace(f.CheckID+f.Code+f.EntityKind+f.Query) == "" {
		return nil, errors.New("cove: removing every record with an issue needs a filter")
	}
	return c.fixFileHealth(ctx, fixID, map[string]any{"all": true, "filter": f})
}

func (c *Client) fixFileHealth(ctx context.Context, fixID FixID, body map[string]any) (*FileHealthFixResult, error) {
	if strings.TrimSpace(string(fixID)) == "" {
		return nil, errors.New("cove: no fix named")
	}
	return itemCall[FileHealthFixResult](ctx, c, http.MethodPost, "/api/file-health/fixes/"+url.PathEscape(string(fixID)), body)
}
