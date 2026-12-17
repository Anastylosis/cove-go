package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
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

// MoveFiles moves files into destinationDir, which must already exist, on the
// server's filesystem (a container path). The basename is kept: Cove cannot
// rename. A file that is a sidecar (a subtitle file scanned as a [Text]) moves
// when given its own id, and is attached to its video by [Client.RescanVideo].
//
// Cove answers 200 with moved 0 when a file of the same name is already in the
// destination, when the file is already in that folder, when the file is
// missing on disk, and (with total 0) for an id it does not know; all return
// the result with [ErrIncomplete], so a caller looks at both folders before
// deciding which it was. A missing destination is a 400
// [*HTTPError] ("Destination directory does not exist"); Cove has no call to
// create a folder. Cove does not check that the destination is inside a
// library path, and neither does this client.
func (c *Client) MoveFiles(ctx context.Context, fileIDs []int, destinationDir string) (MoveResult, error) {
	var r MoveResult
	if len(fileIDs) == 0 {
		return r, errors.New("cove: move needs at least one file id")
	}
	if strings.TrimSpace(destinationDir) == "" {
		return r, errors.New("cove: move needs a destination directory")
	}
	body := map[string]any{"fileIds": fileIDs, "destinationPath": destinationDir}
	if err := c.do(ctx, http.MethodPost, "/api/files/move", body, &r); err != nil {
		return r, err
	}
	if r.Moved < len(fileIDs) || r.Moved < r.Total {
		return r, fmt.Errorf("cove: moved %d of %d files (one of that name may be in the destination, or the file missing on disk): %w", r.Moved, len(fileIDs), ErrIncomplete)
	}
	return r, nil
}

// DeleteFiles removes files from their videos and from disk. Deleting a
// video's primary or only file is a 409 ([ErrConflict]): set another primary
// ([Client.SetPrimaryFile]), or delete the video ([Client.DeleteVideo]).
// Cove removes the bytes shortly after answering, not before. It returns how
// many files Cove deleted, with [ErrIncomplete] if that is fewer than asked.
func (c *Client) DeleteFiles(ctx context.Context, fileIDs []int) (int, error) {
	if len(fileIDs) == 0 {
		return 0, errors.New("cove: delete needs at least one file id")
	}
	var r struct {
		Deleted int `json:"deleted"`
	}
	body := map[string]any{"fileIds": fileIDs, "deleteFromDisk": true}
	if err := c.do(ctx, http.MethodPost, "/api/files/delete", body, &r); err != nil {
		return 0, err
	}
	if r.Deleted < len(fileIDs) {
		return r.Deleted, fmt.Errorf("cove: deleted %d of %d files: %w", r.Deleted, len(fileIDs), ErrIncomplete)
	}
	return r.Deleted, nil
}

// Text is a text item: a document, or a sidecar such as a .srt that a library
// scan found next to a video.
type Text struct {
	ID    int        `json:"id"`
	Title *string    `json:"title"`
	Files []TextFile `json:"files"`
}

// TextFile is a file of a [Text]. Its ID is what [Client.MoveFiles] takes.
type TextFile struct {
	ID        int    `json:"id"`
	Path      string `json:"path"`
	Basename  string `json:"basename"`
	Format    string `json:"format"`
	Size      int64  `json:"size"`
	WordCount *int   `json:"wordCount"`
}

type textFilter struct {
	PathCriterion *stringCriterion `json:"pathCriterion,omitempty"`
}

// FindTextsByPath returns every text with a file whose path contains
// substring, case-insensitively. A sidecar a video rescan attached as a
// caption, but no library scan has seen, is not a text.
func (c *Client) FindTextsByPath(ctx context.Context, substring string) ([]Text, error) {
	if strings.TrimSpace(substring) == "" {
		return nil, errors.New("cove: text lookup needs a path")
	}
	return c.findTexts(ctx, &stringCriterion{Value: substring, Modifier: "includes"})
}

// FindTextByPath returns the text owning the file at path exactly; no match
// gives [ErrNotFound].
func (c *Client) FindTextByPath(ctx context.Context, path string) (*Text, error) {
	ts, err := c.FindTextsByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	for i := range ts {
		for _, f := range ts[i].Files {
			if f.Path == path {
				return &ts[i], nil
			}
		}
	}
	return nil, ErrNotFound
}

func (c *Client) findTexts(ctx context.Context, path *stringCriterion) ([]Text, error) {
	var out []Text
	for pageNum := 1; ; pageNum++ {
		var p page[Text]
		q := filteredQuery[textFilter]{
			FindFilter:   findFilter{Page: pageNum, PerPage: MaxPerPage, Sort: "created_at", Direction: "asc"},
			ObjectFilter: textFilter{PathCriterion: path},
		}
		if err := c.do(ctx, http.MethodPost, "/api/texts/find", q, &p); err != nil {
			return out, err
		}
		out = append(out, p.Items...)
		if len(p.Items) == 0 || len(out) >= p.TotalCount {
			return out, nil
		}
	}
}

// ReadText returns the content of a text item's file as stored on disk, such
// as a subtitle's bytes; a missing id gives [ErrNotFound].
func (c *Client) ReadText(ctx context.Context, textID int) ([]byte, error) {
	var b rawBody
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/texts/%d/file", textID), nil, &b); err != nil {
		return nil, err
	}
	return b, nil
}

// DirEntry is a file or folder on the server's disk.
type DirEntry struct {
	Path        string `json:"path"`
	IsDirectory bool   `json:"isDirectory"`
}

// Browse lists a folder on the server's disk as it is now. Unlike the
// library (videos, texts, [Client.LibraryFolders]), which keeps a file Cove
// once scanned until a clean, it shows only what is there. Cove lists any
// folder it can read, inside the library or not.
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
