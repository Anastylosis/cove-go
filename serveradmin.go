package cove

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Shutdown stops the server a moment after it answers. Whether it starts
// again is up to what runs it.
func (c *Client) Shutdown(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/api/system/shutdown", nil, nil)
}

// LogSeverity is how serious a line of the log is, and the least serious that
// Cove logs.
type LogSeverity string

// Log severities, as Cove's setting has them; its log says "Verbose",
// "Information" and "Fatal", which [Client.Logs] translates.
const (
	LogTrace    LogSeverity = "Trace"
	LogDebug    LogSeverity = "Debug"
	LogInfo     LogSeverity = "Info"
	LogWarning  LogSeverity = "Warning"
	LogError    LogSeverity = "Error"
	LogCritical LogSeverity = "Critical"
)

// inLog is how the log spells a severity.
var inLog = map[LogSeverity]string{LogTrace: "Verbose", LogDebug: "Debug", LogInfo: "Information",
	LogWarning: "Warning", LogError: "Error", LogCritical: "Fatal"}

// LogLevel is how much Cove logs.
type LogLevel struct {
	Level      LogSeverity `json:"level"`
	Configured LogSeverity `json:"configuredLevel"` // what it goes back to after a trace
	// TraceExpiresAt is when a temporary trace ends.
	TraceExpiresAt *time.Time `json:"traceExpiresAt"`
}

// LogLevel returns Cove's log level.
func (c *Client) LogLevel(ctx context.Context) (*LogLevel, error) {
	return itemCall[LogLevel](ctx, c, http.MethodGet, "/api/system/log-level", nil)
}

// SetLogLevel changes Cove's log level and saves it. [LogTrace] is temporary:
// Cove goes back by itself.
func (c *Client) SetLogLevel(ctx context.Context, level LogSeverity) (*LogLevel, error) {
	return itemCall[LogLevel](ctx, c, http.MethodPatch, "/api/system/log-level", map[string]LogSeverity{"level": level})
}

// FFmpegCapabilities is what the server's ffmpeg can do.
type FFmpegCapabilities struct {
	Found        bool      `json:"ffmpegFound"`
	Path         *string   `json:"ffmpegPath"`
	Accelerators []string  `json:"accelerators"`
	Decoders     []string  `json:"decoders"`
	ProbedAt     time.Time `json:"probedAtUtc"`
}

// FFmpegCapabilities returns what the server's ffmpeg can do, probing it
// again when refresh is set.
func (c *Client) FFmpegCapabilities(ctx context.Context, refresh bool) (*FFmpegCapabilities, error) {
	path := "/api/system/ffmpeg-capabilities"
	if refresh {
		path += "?refresh=true"
	}
	return itemCall[FFmpegCapabilities](ctx, c, http.MethodGet, path, nil)
}

// RecomputeDerivedCounts recounts what Cove keeps counted, such as a
// studio's videos, and returns how many entities it went over.
func (c *Client) RecomputeDerivedCounts(ctx context.Context) (int, error) {
	var out struct {
		Entities int `json:"entitiesRecomputed"`
	}
	err := c.do(ctx, http.MethodPost, "/api/system/maintenance/recompute-derived-counts", nil, &out)
	return out.Entities, err
}

// UpdateUIConfig changes settings of the web UI for everyone, by Cove's
// names under "ui" in [Client.Config], dotted for nested ones. An object is
// merged into the one there; the settings not named stay.
func (c *Client) UpdateUIConfig(ctx context.Context, settings map[string]any) error {
	if len(settings) == 0 {
		return errors.New("cove: no UI settings to change")
	}
	return c.do(ctx, http.MethodPost, "/api/system/config/ui", settings, nil)
}

// SetUIConfig sets one web UI setting for everyone, replacing an object
// whole.
func (c *Client) SetUIConfig(ctx context.Context, key string, value any) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("cove: a UI setting needs its key")
	}
	b, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("cove: encode request: %w", err)
	}
	return c.doBody(ctx, http.MethodPut, "/api/system/config/ui/"+url.PathEscape(key), "application/json", b, nil)
}

// UIAssetKind is what an uploaded picture is for.
type UIAssetKind string

// UI asset kinds.
const (
	UIFavicon    UIAssetKind = "favicon"
	UILogo       UIAssetKind = "logo"
	UIBackground UIAssetKind = "background"
)

// UploadUIAsset stores a picture for the web UI and returns its path on the
// server. It shows once that path is saved in the UI's configuration or
// preferences. Cove tells the format by filename's extension: png, jpg, webp
// or svg, and ico except for a background.
func (c *Client) UploadUIAsset(ctx context.Context, kind UIAssetKind, filename string, file io.Reader) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("cove: UI asset: %w", err)
	}
	if _, err := io.Copy(part, file); err != nil {
		return "", fmt.Errorf("cove: UI asset: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("cove: UI asset: %w", err)
	}
	var out struct {
		Path string `json:"path"`
	}
	err = c.doBody(ctx, http.MethodPost, "/api/system/ui/"+url.PathEscape(string(kind)), mw.FormDataContentType(), buf.Bytes(), &out)
	return out.Path, err
}

// UIAsset downloads a picture uploaded for the web UI by its file name, the
// end of its path, with its content type.
func (c *Client) UIAsset(ctx context.Context, name string) ([]byte, string, error) {
	return c.downloadImage(ctx, "/api/system/ui-assets/"+url.PathEscape(name), 0)
}

// Downloader fetches media from some sites into the library.
type Downloader struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	SupportedEntity string   `json:"supportedEntity"` // "Video", "Image", …
	URLPatterns     []string `json:"supportedUrlPatterns"`
	Capabilities    []string `json:"capabilities"`
}

// Downloaders returns the downloaders Cove has.
func (c *Client) Downloaders(ctx context.Context) ([]Downloader, error) {
	var out []Downloader
	return out, c.do(ctx, http.MethodGet, "/api/system/downloaders", nil, &out)
}

// DownloaderMatch is a downloader that can fetch a URL.
type DownloaderMatch struct {
	DownloaderID    string            `json:"downloaderId"`
	DownloaderName  string            `json:"downloaderName"`
	SupportedEntity string            `json:"supportedEntity"`
	URL             string            `json:"normalizedUrl"`
	Label           *string           `json:"label"`
	Qualities       []DownloadQuality `json:"qualityOptions"`
	SourceURL       *string           `json:"sourceUrl"`
}

// DownloadQuality is a version of the media a downloader offers.
type DownloadQuality struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Description *string `json:"description"`
	Width       *int    `json:"width"`
	Height      *int    `json:"height"`
}

// MatchDownloaders returns the downloaders that can fetch mediaURL. Cove may
// visit the site to find out.
func (c *Client) MatchDownloaders(ctx context.Context, mediaURL string) ([]DownloaderMatch, error) {
	var out []DownloaderMatch
	return out, c.do(ctx, http.MethodPost, "/api/system/downloaders/match", map[string]string{"url": mediaURL}, &out)
}

// CheckDownload says why downloading mediaURL would repeat what the library
// has, or "" when it would not. entityID is the item to add it to, or 0 for
// a new one.
func (c *Client) CheckDownload(ctx context.Context, kind Kind, entityID int, mediaURL string) (string, error) {
	body := map[string]any{"url": mediaURL, "entity": kind}
	if entityID > 0 {
		body["entityId"] = entityID
	}
	var out struct {
		Duplicate bool    `json:"isDuplicate"`
		Reason    *string `json:"duplicateReason"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/system/downloaders/preflight", body, &out); err != nil || !out.Duplicate {
		return "", err
	}
	if out.Reason == nil {
		return "duplicate", nil
	}
	return *out.Reason, nil
}

// Download is something for a [Downloader] to fetch, from a
// [DownloaderMatch].
type Download struct {
	DownloaderID string `json:"downloaderId"`
	URL          string `json:"url"`
	SourceURL    string `json:"sourceUrl,omitempty"`
	Entity       Kind   `json:"entity"`             // what to import it as
	EntityID     int    `json:"entityId,omitempty"` // the item to add it to; 0: a new one
	QualityID    string `json:"qualityId,omitempty"`
	DownloadMetadata
	// AllowDuplicate fetches it even when the library has it.
	AllowDuplicate bool `json:"allowDuplicateDownload,omitempty"`
}

// DownloadMetadata says what to do with the metadata a downloader finds; nil
// takes Cove's own settings.
type DownloadMetadata struct {
	Apply            bool  `json:"autoApplyMetadata,omitempty"`
	CreateTags       *bool `json:"createMissingTags,omitempty"`
	CreatePerformers *bool `json:"createMissingPerformers,omitempty"`
	CreateStudio     *bool `json:"createMissingStudio,omitempty"`
	MarkOrganized    *bool `json:"markOrganized,omitempty"`
}

// StartDownload fetches media into the library in a background job and
// returns its id. A URL the library already has gives [ErrConflict] unless
// allowed. The job completes when nothing was fetched too: read [Job.SubTask].
func (c *Client) StartDownload(ctx context.Context, d Download) (string, error) {
	if d.DownloaderID == "" || strings.TrimSpace(d.URL) == "" {
		return "", errors.New("cove: a download needs a downloader and a URL")
	}
	return c.startJob(ctx, "/api/system/downloaders/download", d)
}

// BatchDownload is one item of [Client.StartDownloads]. Without a
// DownloaderID Cove picks one.
type BatchDownload struct {
	DownloaderID string `json:"downloaderId,omitempty"`
	URL          string `json:"url"`
	SourceURL    string `json:"sourceUrl,omitempty"`
	Entity       Kind   `json:"entity"`
	EntityID     int    `json:"entityId,omitempty"` // the item to add it to; 0: a new one
	QualityID    string `json:"qualityId,omitempty"`
	Label        string `json:"label,omitempty"`
	Title        string `json:"title,omitempty"`
	DownloadMetadata
	GalleryIDs []int `json:"galleryIds,omitempty"`
	// Groups is sent under Cove's name for it.
	Groups []VideoGroupMember `json:"groupIds,omitempty"`
}

// DownloadFollowUp is what to do once a batch is in.
type DownloadFollowUp struct {
	ScrapeVideos bool `json:"scrapeVideos,omitempty"`
	DownloadMetadata
	AllowDuplicates bool             `json:"allowDuplicateDownloads,omitempty"`
	Generate        *GenerateOptions `json:"generate,omitempty"`
}

// BatchDownloads is what [Client.StartDownloads] queued.
type BatchDownloads struct {
	JobID  *string `json:"jobId"` // nil: nothing left to fetch
	Queued int     `json:"queuedCount"`
	// Issues are the items left out, and why.
	Issues []DownloadIssue `json:"issues"`
}

// DownloadIssue is an item [Client.StartDownloads] left out.
type DownloadIssue struct {
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Reason string `json:"reason"`
}

// MarshalJSON asks Cove to make the item for a new video, image or gallery:
// without that it skips them, and only the job's text says so.
func (b BatchDownload) MarshalJSON() ([]byte, error) {
	type plain BatchDownload
	b.Entity = Kind(strings.ToLower(string(b.Entity))) // Cove's matches say "Video"
	return json.Marshal(struct {
		plain
		Create bool `json:"createEntityIfMissing,omitempty"`
	}{plain(b), b.EntityID == 0 && (b.Entity == KindVideo || b.Entity == KindImage || b.Entity == KindGallery)})
}

// StartDownloads fetches many items in one background job, leaving out first
// the ones the library has. The job completes even when downloads fail:
// [Job.SubTask] counts them.
func (c *Client) StartDownloads(ctx context.Context, items []BatchDownload, then DownloadFollowUp) (*BatchDownloads, error) {
	if len(items) == 0 {
		return nil, errors.New("cove: no downloads to start")
	}
	return itemCall[BatchDownloads](ctx, c, http.MethodPost, "/api/system/downloaders/download-batch",
		map[string]any{"items": items, "followUp": then, "preflightBeforeQueue": true})
}

// HTTPSStatus is what Cove's own HTTPS listener serves.
type HTTPSStatus struct {
	Enabled   bool     `json:"enabled"`
	Port      *int     `json:"port"`
	HostNames []string `json:"hostNames"`
	// CertificateAuthorityURL is where [Client.HTTPSAuthority] reads.
	CertificateAuthorityURL *string `json:"certificateAuthorityUrl"`
}

// HTTPSStatus returns the state of Cove's own HTTPS listener.
func (c *Client) HTTPSStatus(ctx context.Context) (*HTTPSStatus, error) {
	return itemCall[HTTPSStatus](ctx, c, http.MethodGet, "/api/https", nil)
}

// HTTPSAuthority downloads the certificate of the authority Cove signs its
// HTTPS certificate with, for a device to trust; [ErrNotFound] when HTTPS is
// off. It needs no authentication.
func (c *Client) HTTPSAuthority(ctx context.Context) ([]byte, error) {
	b, _, err := c.downloadImage(ctx, "/api/https/ca.crt", 0)
	return b, err
}

// RevealFile opens the server's own file manager at a file; it only makes
// sense for a Cove on the user's desktop, and is a 500 [*HTTPError] in a
// container.
func (c *Client) RevealFile(ctx context.Context, fileID int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/files/%d/reveal", fileID), nil, nil)
}

// RevealFolder opens the server's own file manager at a folder of the
// library, as [Client.RevealFile].
func (c *Client) RevealFolder(ctx context.Context, folderID int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/files/folders/%d/reveal", folderID), nil, nil)
}

// RestoredDatabase is what [Client.RestoreDatabase] did.
type RestoredDatabase struct {
	Message string `json:"message"`
	Path    string `json:"backupPath"`
	// PreviousPath is a backup of the database as it was before.
	PreviousPath *string `json:"preRestoreBackupPath"`
}

// RestoreDatabase replaces the whole database with a backup at path, a
// server path from [Client.Backup]. Everything since is lost, but for the
// backup Cove makes first. It runs inside the request. With Cove 1.9.0's own
// Docker image it fails halfway and leaves the database empty: see
// docs/usage.md#running-the-server before using it. The HTTP client's timeout
// does not apply, and ctx must not end early: cut off halfway, the database
// stays that way.
func (c *Client) RestoreDatabase(ctx context.Context, path string) (*RestoredDatabase, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("cove: a restore needs a backup's path")
	}
	return itemCall[RestoredDatabase](context.WithValue(ctx, noTimeout{}, true), c, http.MethodPost, "/api/database/restore", map[string]string{"backupPath": path})
}

// RestoreConfig replaces Cove's configuration with a backup at path, a
// server path from [Client.BackupConfig], and applies it at once. None there
// gives [ErrNotFound].
func (c *Client) RestoreConfig(ctx context.Context, path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("cove: a restore needs a backup's path")
	}
	return c.do(ctx, http.MethodPost, "/api/database/config/restore", map[string]string{"backupPath": path}, nil)
}

// DatabaseMigration is what [Client.MigrateDatabase] did.
type DatabaseMigration struct {
	Message string   `json:"message"`
	Applied []string `json:"appliedMigrations"`
	Pending []string `json:"pendingMigrations"`
	// BackupPath is a backup of the database as it was before.
	BackupPath *string `json:"preMigrationBackupPath"`
	Required   bool    `json:"migrationRequired"` // still
}

// MigrateDatabase brings the database up to the server's version, when
// [Status.MigrationRequired], after backing it up. It waits for the end;
// giving up on the request does not stop it.
func (c *Client) MigrateDatabase(ctx context.Context) (*DatabaseMigration, error) {
	return itemCall[DatabaseMigration](ctx, c, http.MethodPost, "/api/database/migrate", nil)
}

// WipedDatabase is what [Client.WipeDatabase] left.
type WipedDatabase struct {
	Message          string  `json:"message"`
	BackupPath       string  `json:"backupPath"`
	ConfigBackupPath *string `json:"configBackupPath"`
	Timestamp        string  `json:"timestamp"`
}

// WipeDatabase deletes the whole library and Cove's saved configuration, after
// backing both up on the server. Media files, accounts, roles, API tokens,
// share links, ratings, favorites, custom field definitions and tag groups
// stay, and Cove goes on with the configuration it has until it restarts or
// saves it again. Ids start again at 1, so **old share links and ratings then
// apply to whatever gets their ids**: revoke the links first. There is
// no undo but [Client.RestoreDatabase] and [Client.RestoreConfig].
func (c *Client) WipeDatabase(ctx context.Context) (*WipedDatabase, error) {
	return itemCall[WipedDatabase](ctx, c, http.MethodPost, "/api/database/wipe", nil)
}

// WipeEngagement deletes what Cove collected about the user on its own: plays,
// sessions, watch time, resume times, visits and the likes derived from them, on every
// entity. Ratings, likes and favorites stay. It returns how many entities it
// reset; [Client.ResetAllActivity] leaves the visits and other interactions.
func (c *Client) WipeEngagement(ctx context.Context) (int, error) {
	var out struct {
		Wiped int `json:"wiped"`
	}
	err := c.do(ctx, http.MethodPost, "/api/engagement/wipe-all", nil, &out)
	return out.Wiped, err
}

// StashLibrary counts what a Stash database holds, or an import brought in.
type StashLibrary struct {
	Videos     int `json:"videos"`
	Performers int `json:"performers"`
	Tags       int `json:"tags"`
	Studios    int `json:"studios"`
	Groups     int `json:"groups"`
	Images     int `json:"images"`
	Galleries  int `json:"galleries"`
}

// StashPreview is what [Client.PreviewStashImport] found.
type StashPreview struct {
	StashLibrary
	// GeneratedFound says Stash's generated files are next to it, at
	// GeneratedPath.
	GeneratedFound bool    `json:"generatedContentFound"`
	GeneratedPath  *string `json:"generatedPath"`
}

// PreviewStashImport reads the Stash database at dbPath, a server path, and
// counts what an import would bring. One Cove cannot read is a 400
// [*HTTPError].
func (c *Client) PreviewStashImport(ctx context.Context, dbPath string) (*StashPreview, error) {
	return itemCall[StashPreview](ctx, c, http.MethodPost, "/api/stash-migration/preview", map[string]string{"stashDbPath": dbPath})
}

// StashImport is a Stash library to import.
type StashImport struct {
	DBPath string // on the server
	// CoveGeneratedPath changes Cove's own generated folder, and saves it,
	// before the import; leave it empty to keep the one it has. Stash's is
	// read from the config.yml beside the database, through PathMappings.
	CoveGeneratedPath string
	SkipGenerated     bool // leave out covers, previews and the like
	// PathMappings turn the paths Stash knew (keys) into Cove's (values).
	PathMappings map[string]string
}

// MarshalJSON sends the mappings as Cove's list, in a stable order.
func (s StashImport) MarshalJSON() ([]byte, error) {
	type mapping struct {
		Source string `json:"source"`
		Target string `json:"target"`
	}
	var ms []mapping
	for _, k := range slices.Sorted(maps.Keys(s.PathMappings)) {
		ms = append(ms, mapping{k, s.PathMappings[k]})
	}
	return json.Marshal(struct {
		DBPath        string    `json:"stashDbPath"`
		GeneratedPath string    `json:"generatedPath,omitempty"`
		Generated     bool      `json:"migrateGeneratedContent"`
		Mappings      []mapping `json:"pathMappings,omitempty"`
	}{s.DBPath, s.CoveGeneratedPath, !s.SkipGenerated, ms})
}

// StartStashImport imports a Stash library in a background job and returns
// its id. Do it once, before Cove scans the same media, and back up first: each
// scene makes a new video, which has no file when Cove already has it. The
// import also adds Stash's library folders and metadata servers, with their
// keys, to Cove's configuration. While one runs, the same database gives its job
// and another one [ErrConflict].
func (c *Client) StartStashImport(ctx context.Context, s StashImport) (string, error) {
	if strings.TrimSpace(s.DBPath) == "" {
		return "", errors.New("cove: a Stash import needs the database's path")
	}
	return c.startJob(ctx, "/api/stash-migration/import", s)
}

// StashImportResult returns how many of each the import took from Stash, those
// it matched to one in the library included. Cove remembers the last 20 until
// it restarts; any other gives [ErrNotFound].
func (c *Client) StashImportResult(ctx context.Context, jobID string) (*StashLibrary, error) {
	return itemCall[StashLibrary](ctx, c, http.MethodGet, "/api/stash-migration/import/"+url.PathEscape(jobID), nil)
}

// UpdateChannel is which Cove releases a server follows.
type UpdateChannel string

// Update channels; [UpdateChannelAuto] is that of the running build.
const (
	UpdateChannelAuto       UpdateChannel = "auto"
	UpdateChannelStable     UpdateChannel = "stable"
	UpdateChannelPrerelease UpdateChannel = "prerelease"
	UpdateChannelNightly    UpdateChannel = "nightly"
)

// AutoUpdate is which updates Cove installs by itself.
type AutoUpdate string

// Automatic updates.
const (
	AutoUpdateOff  AutoUpdate = "off"
	AutoUpdateSafe AutoUpdate = "safe"
	AutoUpdateAll  AutoUpdate = "all"
)

// UpdateSettings are how Cove looks for its own updates.
type UpdateSettings struct {
	CheckEnabled       bool          `json:"checkEnabled"`
	Channel            UpdateChannel `json:"channel"`
	CheckIntervalHours int           `json:"checkIntervalHours"` // 1 to 168
	ShowBanner         bool          `json:"showBanner"`
	AutoUpdate         AutoUpdate    `json:"autoUpdate"`
	AutoUpdateWindow   string        `json:"autoUpdateWindow"` // "03:00-05:00"
}

// UpdateStatus is where Cove stands with its own updates.
type UpdateStatus struct {
	CurrentVersion   string        `json:"currentVersion"`
	Channel          UpdateChannel `json:"channel"`
	EffectiveChannel UpdateChannel `json:"effectiveChannel"`
	InstallKind      string        `json:"installKind"` // "docker", …
	LaunchMode       string        `json:"launchMode"`
	// CanApply says Cove can update itself; a container cannot.
	CanApply          bool       `json:"canApply"`
	CannotApplyReason *string    `json:"cannotApplyReason"`
	RuntimeID         *string    `json:"rid"`
	Available         bool       `json:"updateAvailable"`
	Latest            *Release   `json:"latest"`
	LastCheckedAt     *time.Time `json:"lastCheckedAt"`
	LastError         *string    `json:"lastError"`
	// ApplyState is "idle" when no update is being installed.
	ApplyState         string         `json:"applyState"`
	ApplyMessage       *string        `json:"applyMessage"`
	ApplyJobID         *string        `json:"applyJobId"`
	FailedVersion      *string        `json:"failedVersion"`
	LogTail            *string        `json:"logTail"`
	CanRevert          bool           `json:"previousVersionAvailable"`
	PreviousVersion    *string        `json:"previousVersion"`
	CannotRevertReason *string        `json:"revertUnavailableReason"`
	OtherInstances     []string       `json:"otherInstancesSharingBinary"`
	ManualRestart      bool           `json:"manualRestart"`
	ShowBanner         bool           `json:"showBanner"`
	ReleasesURL        *string        `json:"releasesUrl"`
	Settings           UpdateSettings `json:"settings"`
}

// Release is a version of Cove on offer.
type Release struct {
	Version           string     `json:"version"`
	PublishedAt       *time.Time `json:"publishedAt"`
	Notes             *string    `json:"notesMarkdown"`
	NotesURL          *string    `json:"notesUrl"`
	AssetName         *string    `json:"assetName"`
	AssetSize         *int64     `json:"assetSize"`
	RequiresMigration *bool      `json:"requiresMigration"`
	PreviousOutcome   *string    `json:"previousOutcome"`
}

// UpdateStatus returns where Cove stands with its own updates.
func (c *Client) UpdateStatus(ctx context.Context) (*UpdateStatus, error) {
	return itemCall[UpdateStatus](ctx, c, http.MethodGet, "/api/updates/status", nil)
}

// CheckForUpdate has Cove look for a new version now, at most once a minute:
// sooner is a 429 [*HTTPError], which [IsRetryable] accepts.
func (c *Client) CheckForUpdate(ctx context.Context) (*UpdateStatus, error) {
	return itemCall[UpdateStatus](ctx, c, http.MethodPost, "/api/updates/check", nil)
}

// validWindow says whether Cove takes w: two different times as "03:00-05:00".
func validWindow(w string) bool {
	from, to, ok := strings.Cut(strings.TrimSpace(w), "-")
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	for _, s := range []string{from, to} {
		if _, err := time.Parse("15:04", s); err != nil || len(s) != 5 {
			return false
		}
	}
	return ok && from != to
}

// SaveUpdateSettings replaces the update settings; start from
// [UpdateStatus.Settings]. A value Cove would replace with its default without
// a word is refused.
func (c *Client) SaveUpdateSettings(ctx context.Context, s UpdateSettings) (*UpdateStatus, error) {
	if !slices.Contains([]UpdateChannel{UpdateChannelAuto, UpdateChannelStable, UpdateChannelPrerelease, UpdateChannelNightly}, s.Channel) ||
		!slices.Contains([]AutoUpdate{AutoUpdateOff, AutoUpdateSafe, AutoUpdateAll}, s.AutoUpdate) ||
		s.CheckIntervalHours < 1 || s.CheckIntervalHours > 168 || !validWindow(s.AutoUpdateWindow) {
		return nil, fmt.Errorf("cove: update settings %+v: a channel, interval, mode or window Cove does not take", s)
	}
	return itemCall[UpdateStatus](ctx, c, http.MethodPut, "/api/updates/settings", s)
}

// UpdateAction is Cove's answer to a request to change its version.
type UpdateAction struct {
	JobID   *string `json:"jobId"`
	Message string  `json:"message"`
}

// ApplyUpdate installs the version on offer and restarts Cove into it, after a
// backup. version, when set, must still be the one on offer
// ([UpdateStatus.Latest]). [ErrConflict] means that it is not, that nothing is on
// offer, that an update is under way, or that jobs are running, which force
// interrupts. An install that cannot update itself, such as a container, answers
// 400.
func (c *Client) ApplyUpdate(ctx context.Context, version string, force bool) (*UpdateAction, error) {
	body := map[string]any{"force": force}
	if version != "" {
		body["version"] = version
	}
	return itemCall[UpdateAction](ctx, c, http.MethodPost, "/api/updates/apply", body)
}

// RevertUpdate goes back to the version the last update replaced, when
// [UpdateStatus.CanRevert], and restarts Cove.
func (c *Client) RevertUpdate(ctx context.Context) (*UpdateAction, error) {
	return itemCall[UpdateAction](ctx, c, http.MethodPost, "/api/updates/revert", nil)
}

// RandomVideos returns up to count videos picked at random, among those
// matching the search q when it is set (Cove's default, 24, when count is not
// positive).
func (c *Client) RandomVideos(ctx context.Context, q string, count int) ([]Video, error) {
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if count > 0 {
		v.Set("count", strconv.Itoa(count))
	}
	var out []Video
	if err := c.do(ctx, http.MethodGet, withQuery("/api/videos/wall", v), nil, &out); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].scrub()
	}
	return out, nil
}

// VideoListFilter narrows [Client.VideosWithGroups].
type VideoListFilter struct {
	Title        string // a substring of the title
	StudioID     int
	TagIDs       []int // any of them
	PerformerIDs []int // any of them
	MinRating    int
	// Setting one of these leaves groups out.
	Organized *bool
	GroupID   int
	GalleryID int
	IsVR      *bool // videos only; groups stay
}

// VideoListEntry is a video or a group: one of the two is set.
type VideoListEntry struct {
	Kind  string `json:"kind"` // "video" or "compilation"
	ID    int    `json:"id"`
	Video *Video `json:"video"`
	Group *Group `json:"group"`
}

// VideosWithGroups returns one page of the
// videos and, among them, the groups set to show in video lists
// ([Group.ShowInVideoLists]), oldest first, plus the total.
func (c *Client) VideosWithGroups(ctx context.Context, f VideoListFilter, o ListOptions) ([]VideoListEntry, int, error) {
	v, err := o.values(entityList)
	if err != nil {
		return nil, 0, err
	}
	for k, s := range map[string]string{"title": f.Title, "tagIds": joinInts(f.TagIDs), "performerIds": joinInts(f.PerformerIDs)} {
		if s != "" {
			v.Set(k, s)
		}
	}
	for k, n := range map[string]int{"studioId": f.StudioID, "rating": f.MinRating, "groupId": f.GroupID, "galleryId": f.GalleryID} {
		if n > 0 {
			v.Set(k, strconv.Itoa(n))
		}
	}
	for k, b := range map[string]*bool{"organized": f.Organized, "isVr": f.IsVR} {
		if b != nil {
			v.Set(k, strconv.FormatBool(*b))
		}
	}
	var p page[VideoListEntry]
	if err := c.do(ctx, http.MethodGet, withQuery("/api/videos/with-compilations", v), nil, &p); err != nil {
		return nil, 0, err
	}
	for _, e := range p.Items {
		if e.Video != nil {
			e.Video.scrub()
		}
		if e.Group != nil {
			e.Group.scrub()
		}
	}
	return p.Items, p.TotalCount, nil
}

func joinInts(ids []int) string {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = strconv.Itoa(id)
	}
	return strings.Join(s, ",")
}
