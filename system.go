package cove

import (
	"context"
	"net/http"
	"net/url"
)

// Status is Cove's /api/system/status, which needs no authentication.
type Status struct {
	Version           string `json:"version"`
	AuthEnabled       bool   `json:"authEnabled"`
	MigrationRequired bool   `json:"migrationRequired"`
	// SFWMode hides adult performer fields in Cove's interface.
	SFWMode bool `json:"sfwMode"`
}

// Status reports the server's version and whether authentication is on.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	var s Status
	if err := c.do(ctx, http.MethodGet, "/api/system/status", nil, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Stats is the library totals from /api/system/stats.
type Stats struct {
	VideoCount     int `json:"videoCount"`
	TextCount      int `json:"textCount"`
	PerformerCount int `json:"performerCount"`
	StudioCount    int `json:"studioCount"`
	TagCount       int `json:"tagCount"`
	// VideoFileSize is in bytes, VideoDuration in seconds.
	VideoFileSize int64   `json:"videoFileSize"`
	TotalFileSize int64   `json:"totalFileSize"`
	VideoDuration float64 `json:"videoDuration"`
	// EstimatedCounts names the counts that are PostgreSQL's estimate
	// rather than exact, such as "segmentCount".
	EstimatedCounts []string `json:"estimatedCounts"`
}

// Stats returns the library totals.
func (c *Client) Stats(ctx context.Context) (*Stats, error) {
	var s Stats
	if err := c.do(ctx, http.MethodGet, "/api/system/stats", nil, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// LibraryFolder is a folder under one of Cove's library paths.
type LibraryFolder struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	HasChildren bool   `json:"hasChildren"`
}

// LibraryFolders lists the folders directly under parent, a server path; an
// empty parent lists the library roots.
func (c *Client) LibraryFolders(ctx context.Context, parent string) ([]LibraryFolder, error) {
	path := "/api/metadata/library-folders"
	if parent != "" {
		path += "?path=" + url.QueryEscape(parent)
	}
	var out []LibraryFolder
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// BackupInfo describes a database backup Cove wrote.
type BackupInfo struct {
	// Path is on the server; Cove offers no way to download it.
	Path      string `json:"backupPath"`
	SizeBytes int64  `json:"sizeBytes"`
	Timestamp string `json:"timestamp"`
}

// Backup dumps the database to a file on the server and says where, once the
// dump is done; on a large library that can outlast the default timeout.
func (c *Client) Backup(ctx context.Context) (*BackupInfo, error) {
	var b BackupInfo
	if err := c.do(ctx, http.MethodPost, "/api/database/backup", nil, &b); err != nil {
		return nil, err
	}
	return &b, nil
}
