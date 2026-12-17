package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Duplicate search match types.
const (
	// MatchFingerprint groups byte-identical files (same oshash or md5).
	MatchFingerprint = "fingerprint"
	// MatchPhash groups files with the same perceptual hash: transcodes and
	// remuxes of one video, not cuts.
	MatchPhash = "phash"
)

// DuplicateSearch is the request for [Client.StartDuplicateSearch].
type DuplicateSearch struct {
	// MatchType is [MatchFingerprint] or [MatchPhash]. Cove treats an unknown
	// one as fingerprint, so anything else is refused.
	MatchType string `json:"matchType"`
	// Distance is the phash Hamming distance allowed, at most this many bits
	// and capped at 16 by Cove. Groups are transitive: A near B and B near C
	// put all three together.
	Distance int `json:"distance"`
	// DurationDiff is the duration difference allowed, in seconds; 0 is
	// strict. It is always sent: Cove reads a missing one as a tolerance.
	DurationDiff float64 `json:"durationDiff"`
	// IncludePaths and ExcludePaths limit the search to, or keep it out of,
	// server paths.
	IncludePaths    []string `json:"includePaths,omitempty"`
	ExcludePaths    []string `json:"excludePaths,omitempty"`
	MinimumDuration float64  `json:"minimumDuration,omitempty"`
}

// DuplicateSearchStarted is Cove's answer to a new search.
type DuplicateSearchStarted struct {
	SearchID string `json:"searchId"`
	JobID    string `json:"jobId"`
	// CandidateCount is 0 in Cove 1.8.0 whatever the library holds.
	CandidateCount int `json:"candidateCount"`
}

// StartDuplicateSearch starts a background search. Wait for JobID with
// [Client.WaitJob], then read [Client.DuplicateGroups]. Cove keeps a search
// for seven days; [Client.DeleteDuplicateSearch] drops it sooner.
func (c *Client) StartDuplicateSearch(ctx context.Context, s DuplicateSearch) (*DuplicateSearchStarted, error) {
	if s.MatchType != MatchFingerprint && s.MatchType != MatchPhash {
		return nil, fmt.Errorf("cove: unknown duplicate match type %q", s.MatchType)
	}
	var out DuplicateSearchStarted
	if err := c.do(ctx, http.MethodPost, "/api/videos/duplicate-searches", s, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DuplicateGroup is a set of videos Cove thinks are the same.
type DuplicateGroup struct {
	ID       int    `json:"id"`
	Position int    `json:"position"`
	Status   string `json:"status"`
	// Videos are complete, as [Client.GetVideo] gives, but without
	// fingerprints.
	Videos []Video `json:"videos"`
	// KeepVideoIDs are the videos Cove's keeper rules would keep.
	KeepVideoIDs     []int `json:"keepVideoIds"`
	FileIDs          []int `json:"fileIds"`
	KeepFileIDs      []int `json:"keepFileIds"`
	ReclaimableBytes int64 `json:"reclaimableBytes"`
}

// VideoIDs returns the ids of the group's videos.
func (g DuplicateGroup) VideoIDs() []int {
	ids := make([]int, len(g.Videos))
	for i, v := range g.Videos {
		ids[i] = v.ID
	}
	return ids
}

// DuplicateSearchInfo is the state of a search.
type DuplicateSearchInfo struct {
	ID               string  `json:"id"`
	JobID            *string `json:"jobId"`
	MatchType        string  `json:"matchType"`
	Status           string  `json:"status"`
	Error            *string `json:"error"`
	GroupCount       int     `json:"groupCount"`
	VideoCount       int     `json:"videoCount"`
	ReclaimableBytes int64   `json:"reclaimableBytes"`
}

// DuplicateSearchInfo returns a search's state; an expired or unknown id gives
// [ErrNotFound].
func (c *Client) DuplicateSearchInfo(ctx context.Context, searchID string) (*DuplicateSearchInfo, error) {
	if searchID == "" {
		return nil, errors.New("cove: empty search id")
	}
	var out DuplicateSearchInfo
	if err := c.do(ctx, http.MethodGet, "/api/videos/duplicate-searches/"+url.PathEscape(searchID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DuplicateGroups returns every group of a finished search, in Cove's order.
func (c *Client) DuplicateGroups(ctx context.Context, searchID string) ([]DuplicateGroup, error) {
	if searchID == "" {
		return nil, errors.New("cove: empty search id")
	}
	const perPage = 100
	var out []DuplicateGroup
	for pageNum := 1; ; pageNum++ {
		var p page[DuplicateGroup]
		path := fmt.Sprintf("/api/videos/duplicate-searches/%s/groups?page=%d&perPage=%d", url.PathEscape(searchID), pageNum, perPage)
		if err := c.do(ctx, http.MethodGet, path, nil, &p); err != nil {
			return out, err
		}
		for i := range p.Items {
			for j := range p.Items[i].Videos {
				p.Items[i].Videos[j].scrub()
			}
		}
		out = append(out, p.Items...)
		if len(p.Items) == 0 || len(out) >= p.TotalCount {
			return out, nil
		}
	}
}

// DeleteDuplicateSearch drops a search and its groups.
func (c *Client) DeleteDuplicateSearch(ctx context.Context, searchID string) error {
	if searchID == "" {
		return errors.New("cove: empty search id")
	}
	return c.do(ctx, http.MethodDelete, "/api/videos/duplicate-searches/"+url.PathEscape(searchID), nil, nil)
}
