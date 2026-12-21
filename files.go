package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// ErrIncomplete means Cove accepted a file operation but did not apply it to
// every file; Cove reports that with a 200 and a short count, not an error.
var ErrIncomplete = errors.New("cove: not every file was changed")

// MoveResult is how many of the files a move touched.
type MoveResult struct {
	Moved int `json:"moved"`
	Total int `json:"total"`
}

// MoveFiles moves files into destinationDir, an existing server folder,
// keeping their names. A file Cove did not move comes back as [ErrIncomplete];
// see docs/usage.md#moving-and-deleting-files for when.
func (c *Client) MoveFiles(ctx context.Context, fileIDs []int, destinationDir string) (MoveResult, error) {
	var r MoveResult
	if len(fileIDs) == 0 {
		return r, errors.New("cove: move needs at least one file id")
	}
	if strings.TrimSpace(destinationDir) == "" {
		return r, errors.New("cove: move needs a destination directory")
	}
	fileIDs = unique(fileIDs)
	body := map[string]any{"fileIds": fileIDs, "destinationPath": destinationDir}
	if err := c.do(ctx, http.MethodPost, "/api/files/move", body, &r); err != nil {
		return r, err
	}
	if r.Moved < len(fileIDs) || r.Moved < r.Total {
		return r, fmt.Errorf("cove: moved %d of %d files (one of that name may be in the destination, or the file missing on disk): %w", r.Moved, len(fileIDs), ErrIncomplete)
	}
	return r, nil
}

// DeleteFiles removes files from their items and from disk, and returns how
// many went ([ErrIncomplete] if fewer than asked). A video's primary or only
// file gives [ErrConflict]; the only file of an image, audio, text or gallery
// is deleted and leaves the item without one.
func (c *Client) DeleteFiles(ctx context.Context, fileIDs []int) (int, error) {
	if len(fileIDs) == 0 {
		return 0, errors.New("cove: delete needs at least one file id")
	}
	var r struct {
		Deleted int `json:"deleted"`
	}
	fileIDs = unique(fileIDs)
	body := map[string]any{"fileIds": fileIDs, "deleteFromDisk": true}
	if err := c.do(ctx, http.MethodPost, "/api/files/delete", body, &r); err != nil {
		return 0, err
	}
	if r.Deleted < len(fileIDs) {
		return r.Deleted, fmt.Errorf("cove: deleted %d of %d files: %w", r.Deleted, len(fileIDs), ErrIncomplete)
	}
	return r.Deleted, nil
}

// DirEntry is a file or folder on the server's disk.
type DirEntry struct {
	Path        string `json:"path"`
	IsDirectory bool   `json:"isDirectory"`
}

// Browse lists a folder on the server's disk as it is now, inside the
// library or not.
func (c *Client) Browse(ctx context.Context, dir string) ([]DirEntry, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("cove: browse needs a folder")
	}
	var out []DirEntry
	if err := c.do(ctx, http.MethodGet, "/api/files/browse?path="+url.QueryEscape(dir), nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// unique drops repeated ids, which Cove counts once.
func unique(ids []int) []int {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	return slices.Compact(ids)
}
