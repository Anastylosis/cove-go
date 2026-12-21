package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// What images, galleries, audios, texts and segments share.

// MediaDeletion says what goes with a deleted image, audio or text besides
// the record.
type MediaDeletion struct {
	// Files deletes the files from disk; without it they stay and a later
	// scan imports them again.
	Files bool `json:"deleteFiles,omitempty"`
	// Generated deletes what Cove generated for the item.
	Generated bool `json:"deleteGenerated,omitempty"`
}

// Totals is the size of a set of library items.
type Totals struct {
	Count       int     `json:"count"`
	DurationSec float64 `json:"duration"` // audios and segments only
	FileSize    int64   `json:"fileSize"` // bytes; not for segments
}

// itemFilter holds the criteria the item filters have in common.
type itemFilter struct {
	path, title             string
	studios, performers     []int
	tags, galleries, groups []int
	extra                   map[string]any
}

func (f itemFilter) object() map[string]any {
	o := map[string]any{}
	for k, v := range map[string]string{"pathCriterion": f.path, "titleCriterion": f.title} {
		if v != "" {
			o[k] = stringCriterion{Value: v, Modifier: "includes"}
		}
	}
	for k, v := range map[string][]int{"studiosCriterion": f.studios, "performersCriterion": f.performers,
		"tagsCriterion": f.tags, "galleriesCriterion": f.galleries, "groupsCriterion": f.groups} {
		if len(v) > 0 {
			o[k] = multiIDCriterion{Value: v, Modifier: "includes"}
		}
	}
	for k, v := range f.extra {
		o[k] = v
	}
	return o
}

// findItems returns one page of a kind, in creation order.
func findItems[T any](ctx context.Context, c *Client, kind Kind, filter map[string]any, pageNum, perPage int) ([]T, int, error) {
	var p page[T]
	if err := c.do(ctx, http.MethodPost, "/api/"+kind.plural()+"/find", itemQuery(filter, pageNum, perPage), &p); err != nil {
		return nil, 0, err
	}
	return p.Items, p.TotalCount, nil
}

// itemQuery sorts by creation: see docs/design.md#stable-paging.
func itemQuery(filter map[string]any, pageNum, perPage int) filteredQuery[map[string]any] {
	if pageNum < 1 {
		pageNum = 1
	}
	if perPage < 1 || perPage > MaxPerPage {
		perPage = MaxPerPage
	}
	return filteredQuery[map[string]any]{
		FindFilter:   findFilter{Page: pageNum, PerPage: perPage, Sort: "created_at", Direction: "asc"},
		ObjectFilter: filter,
	}
}

// findAllPages collects every page find returns.
func findAllPages[T any](find func(pageNum int) ([]T, int, error)) ([]T, error) {
	var out []T
	for pageNum := 1; ; pageNum++ {
		items, total, err := find(pageNum)
		if err != nil {
			return out, err
		}
		out = append(out, items...)
		if len(items) == 0 || len(out) >= total {
			return out, nil
		}
	}
}

func (c *Client) totals(ctx context.Context, kind Kind, filter map[string]any) (*Totals, error) {
	var out Totals
	if err := c.do(ctx, http.MethodPost, "/api/"+kind.plural()+"/aggregate", itemQuery(filter, 1, 1), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// itemCall sends an update, creation or read that answers with the item.
func itemCall[T any](ctx context.Context, c *Client, method, path string, body any) (*T, error) {
	var out T
	if err := c.do(ctx, method, path, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func itemPath(kind Kind, id int) string {
	return fmt.Sprintf("/api/%s/%d", kind.plural(), id)
}

// itemFromFile imports one file as Cove sees it, without a scan.
func itemFromFile[T any](ctx context.Context, c *Client, kind Kind, path string) (*T, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("cove: importing a file needs its path")
	}
	return itemCall[T](ctx, c, http.MethodPost, "/api/"+kind.plural()+"/from-file", map[string]string{"filePath": path})
}

// clearItemBody builds an update that empties fields: Cove clears an item's
// strings and date when sent blank, and its studio through clearFields.
func clearItemBody[F ~string](kind Kind, allowed, fields []F) (map[string]any, error) {
	if _, err := clearBody(string(kind), allowed, fields); err != nil {
		return nil, err
	}
	body := map[string]any{}
	for _, f := range fields {
		if f == "studioId" {
			body["clearFields"] = []string{"studioId"}
			continue
		}
		body[string(f)] = ""
	}
	return body, nil
}

func (c *Client) deleteItem(ctx context.Context, kind Kind, id int, d MediaDeletion) error {
	q := url.Values{"deleteFile": {strconv.FormatBool(d.Files)}, "deleteGenerated": {strconv.FormatBool(d.Generated)}}
	return c.do(ctx, http.MethodDelete, itemPath(kind, id)+"?"+q.Encode(), nil, nil)
}

func (c *Client) deleteItems(ctx context.Context, kind Kind, ids []int, d MediaDeletion) (string, error) {
	if len(ids) == 0 {
		return "", errors.New("cove: bulk delete needs ids")
	}
	body, err := mergeJSON(map[string]any{"ids": ids}, d)
	if err != nil {
		return "", err
	}
	var out struct {
		JobID string `json:"jobId"`
	}
	if err := c.do(ctx, http.MethodDelete, "/api/"+kind.plural()+"/bulk", body, &out); err != nil {
		return "", err
	}
	return out.JobID, nil
}
