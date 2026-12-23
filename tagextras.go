package cove

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// TagGraph is the tag hierarchy as nodes and parent-to-child links.
type TagGraph struct {
	Nodes      []TagGraphNode `json:"items"`
	Links      []TagGraphLink `json:"links"`
	TotalCount int            `json:"totalCount"`
}

// TagGraphNode is one tag of a [TagGraph], with its usage counts.
type TagGraphNode struct {
	ID              int     `json:"id"`
	Name            string  `json:"name"`
	Favorite        bool    `json:"favorite"`
	Description     *string `json:"description"`
	ImagePath       *string `json:"imagePath"`
	TagGroupID      *int    `json:"tagGroupId"`
	TagGroupName    *string `json:"tagGroupName"`
	TagGroupColor   *string `json:"tagGroupColor"`
	ParentIDs       []int   `json:"parentIds"`
	ChildIDs        []int   `json:"childIds"`
	TotalUsageCount int     `json:"totalUsageCount"`
	VideoCount      int     `json:"videoCount"`
	SegmentCount    int     `json:"segmentCount"`
	ImageCount      int     `json:"imageCount"`
	GalleryCount    int     `json:"galleryCount"`
	GroupCount      int     `json:"groupCount"`
	PerformerCount  int     `json:"performerCount"`
	StudioCount     int     `json:"studioCount"`
}

// TagGraphLink joins a parent tag (Source) to a child (Target).
type TagGraphLink struct {
	Source int `json:"sourceId"`
	Target int `json:"targetId"`
}

// TagGraph returns the tags matching criteria (Cove's TagFilter, as in
// [VideoFilter.Criteria]; nil for all), at most 5000, and the links among
// them.
func (c *Client) TagGraph(ctx context.Context, criteria map[string]any) (*TagGraph, error) {
	body := map[string]any{"findFilter": map[string]int{"perPage": 5000}} // 25 without
	if criteria != nil {
		body["objectFilter"] = criteria
	}
	var g TagGraph
	if err := c.do(ctx, http.MethodPost, "/api/tags/graph", body, &g); err != nil {
		return nil, err
	}
	for i := range g.Nodes {
		scrubImage(&g.Nodes[i].ImagePath)
	}
	return &g, nil
}

// TagSegment is a segment of a video carrying a tag.
type TagSegment struct {
	ID         int      `json:"id"`
	Title      *string  `json:"title"`
	StartSec   float64  `json:"startSec"`
	EndSec     *float64 `json:"endSec"`
	Kind       string   `json:"kind"`
	SourceKey  string   `json:"sourceKey"`
	Confidence *float64 `json:"confidence"`
	VideoID    int      `json:"videoId"`
	VideoTitle string   `json:"videoTitle"`
}

// TagSegments returns up to count segments carrying the tag (Cove's
// default, 100, when count is not positive; it gives at most 250).
func (c *Client) TagSegments(ctx context.Context, tagID, count int) ([]TagSegment, error) {
	path := fmt.Sprintf("/api/tags/%d/segments", tagID)
	if count > 0 {
		path += fmt.Sprintf("?count=%d", count)
	}
	var out []TagSegment
	return out, c.do(ctx, http.MethodGet, path, nil, &out)
}

// SegmentTitles returns the distinct titles of video segments, those
// containing q (case-insensitively) when q is set, alphabetically or, with
// byCount, most used first.
func (c *Client) SegmentTitles(ctx context.Context, q string, byCount bool) ([]string, error) {
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if byCount {
		v.Set("sort", "count")
	}
	path := "/api/tags/segment-titles"
	if len(v) > 0 {
		path += "?" + v.Encode()
	}
	var out []string
	return out, c.do(ctx, http.MethodGet, path, nil, &out)
}
