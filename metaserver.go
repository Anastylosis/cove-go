package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// MetadataServer is a metadata server (a stash-box such as StashDB) that
// Cove is configured to query. Cove holds the API key; it is never read here.
type MetadataServer struct {
	Endpoint string `json:"endpoint"`
	Name     string `json:"name"`
}

// MetadataServers returns the servers in Cove's configuration. Cove queries
// them itself, so a caller cannot supply its own credentials.
func (c *Client) MetadataServers(ctx context.Context) ([]MetadataServer, error) {
	var cfg struct {
		Scraping struct {
			MetadataServers []MetadataServer `json:"metadataServers"`
		} `json:"scraping"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/system/config", nil, &cfg); err != nil {
		return nil, err
	}
	return cfg.Scraping.MetadataServers, nil
}

// MetadataFingerprint is a hash a metadata server holds for a video.
type MetadataFingerprint struct {
	Algorithm string `json:"algorithm"`
	Hash      string `json:"hash"`
	// Duration is the length of the file the hash came from, in seconds.
	Duration *int `json:"duration"`
	// Submissions counts the users who submitted the hash.
	Submissions *int `json:"submissions"`
}

// MetadataServerVideo is a video entry on a metadata server.
type MetadataServerVideo struct {
	Endpoint   string  `json:"endpoint"`
	ServerName string  `json:"metadataServerName"`
	ID         string  `json:"id"`
	Title      *string `json:"title"`
	Code       *string `json:"code"`
	Date       *string `json:"date"`
	Details    *string `json:"details"`
	Director   *string `json:"director"`
	ImageURL   *string `json:"imageUrl"`
	StudioName *string `json:"studioName"`
	// Duration is the entry's length in whole seconds, when the server has
	// one.
	Duration       *int                  `json:"duration"`
	PerformerNames []string              `json:"performerNames"`
	TagNames       []string              `json:"tagNames"`
	URLs           []string              `json:"urls"`
	Fingerprints   []MetadataFingerprint `json:"fingerprints"`
	// MatchCount is how many of the video's fingerprints matched.
	MatchCount            int      `json:"matchCount"`
	ProductionDate        *string  `json:"productionDate"`
	FingerprintAlgorithms []string `json:"fingerprintAlgorithms"`
	// The candidates say which of the entry's studio, performers and tags
	// already exist in the library.
	StudioCandidate     *MetadataServerCandidate  `json:"studioCandidate"`
	PerformerCandidates []MetadataServerCandidate `json:"performerCandidates"`
	TagCandidates       []MetadataServerCandidate `json:"tagCandidates"`
	// Research fields: Confidence (0 to 1, nil when not scored) and the
	// Signals behind it; Rejected when marked not a match; AlsoOn, the same
	// entry on other servers.
	Confidence *float64            `json:"confidence"`
	Signals    []MatchSignal       `json:"signals"`
	Rejected   bool                `json:"rejected"`
	AlsoOn     []MatchServerRecord `json:"alsoOn"`
	// ReplacesLinks are the video's links to another entry this one would
	// take the place of.
	ReplacesLinks []MatchServerRecord `json:"replacesLinks"`
}

// MetadataServerCandidate is a studio, performer or tag of a metadata-server
// entry, and the library entity it matches, if any.
type MetadataServerCandidate struct {
	RemoteID       string   `json:"remoteId"`
	Name           string   `json:"name"`
	Disambiguation *string  `json:"disambiguation"`
	Gender         *string  `json:"gender"`
	ExistsLocally  bool     `json:"existsLocally"`
	LocalID        *int     `json:"localId"`
	LocalName      *string  `json:"localName"`
	Aliases        []string `json:"aliases"`
}

// MetadataSearch narrows [Client.SearchVideoMetadataServer].
type MetadataSearch struct {
	// Term is a free-text query; empty searches by the video's fingerprints.
	Term string
	// Endpoint limits the search to one configured server.
	Endpoint string
	// Strategy is Cove's name for how to search; empty is Cove's default.
	Strategy string
}

// SearchVideoMetadataServer has Cove search its metadata servers for a video;
// see docs/usage.md#metadata-servers for what an empty answer means.
func (c *Client) SearchVideoMetadataServer(ctx context.Context, videoID int, s MetadataSearch) ([]MetadataServerVideo, error) {
	q := url.Values{}
	if s.Term != "" {
		q.Set("term", s.Term)
	}
	if s.Endpoint != "" {
		q.Set("endpoint", s.Endpoint)
	}
	if s.Strategy != "" {
		q.Set("strategy", s.Strategy)
	}
	path := fmt.Sprintf("/api/videos/%d/metadata-server/search", videoID)
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var out []MetadataServerVideo
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FetchMetadataServerVideos fetches entries from one configured server by
// their ids, leaving out those it does not have.
func (c *Client) FetchMetadataServerVideos(ctx context.Context, endpoint string, ids []string) ([]MetadataServerVideo, error) {
	var out []MetadataServerVideo
	return out, c.fetchRemote(ctx, "videos", endpoint, ids, &out)
}

func (c *Client) fetchRemote(ctx context.Context, kind, endpoint string, ids []string, out any) error {
	if endpoint == "" || len(ids) == 0 {
		return errors.New("cove: lookup needs an endpoint and ids")
	}
	body := map[string]any{"endpoint": endpoint, "ids": ids}
	return c.do(ctx, http.MethodPost, "/api/"+kind+"/metadata-server/find-by-ids", body, out)
}
