package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ScrapedVideo is what one of Cove's scrapers read from a page. Scrapers are
// Stash-format YAML (or Cove's own); the fields are the ones a tagging tool
// compares and fills. Each is read under every name Cove itself takes for it,
// such as Synopsis for Details.
type ScrapedVideo struct {
	// ScraperID is the scraper Cove picked for the URL.
	ScraperID      string
	Title          string
	Code           string
	Date           string
	Details        string
	Director       string
	URLs           []string
	StudioName     string
	PerformerNames []string
	TagNames       []string
	// RemoteSiteID is the metadata-server id a scraper reported, if any.
	RemoteSiteID string
}

// ScrapeVideoURL asks Cove to scrape a page with the video scrapers
// whose URL patterns match it, one after another until one reads something. No
// scraper for the URL, or none that read anything, gives [ErrNotFound]; one that
// failed is another error. Cove fetches the page itself.
func (c *Client) ScrapeVideoURL(ctx context.Context, pageURL string) (*ScrapedVideo, error) {
	if strings.TrimSpace(pageURL) == "" {
		return nil, errors.New("cove: scrape needs a URL")
	}
	var out struct {
		ScraperID string                     `json:"scraperId"`
		Result    map[string]json.RawMessage `json:"result"`
	}
	body := map[string]string{"url": pageURL, "entityType": "video"}
	err := c.do(ctx, http.MethodPost, "/api/system/scrapers/scrape-url-auto", body, &out)
	var he *HTTPError
	if errors.As(err, &he) && he.StatusCode == http.StatusNotFound {
		// Cove's two "nothing here" answers; any other 404 is an error.
		var msg struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal([]byte(he.Body), &msg)
		switch msg.Error {
		case "No scraper matched this URL", "Matching scrapers returned no results":
			return nil, fmt.Errorf("cove: scrape %s: %s: %w", pageURL, msg.Error, ErrNotFound)
		}
		// Not wrapped: an HTTPError 404 would read as ErrNotFound.
		return nil, fmt.Errorf("cove: scrape %s: %s", pageURL, he.Error())
	}
	if err != nil {
		return nil, err
	}
	if len(out.Result) == 0 {
		return nil, fmt.Errorf("cove: scrape %s: empty result: %w", pageURL, ErrNotFound)
	}
	r := scrapeResult(out.Result)
	v := &ScrapedVideo{
		ScraperID:      out.ScraperID,
		Title:          r.first("Title", "Name"),
		Code:           r.first("Code"),
		Date:           r.first("Date", "ReleaseDate"),
		Details:        r.first("Details", "Description", "Synopsis"),
		Director:       r.first("Director"),
		URLs:           r.all("URLs", "URL"),
		StudioName:     r.first("Studio", "StudioName"),
		PerformerNames: r.names("Performers", "Performer", "PerformerNames"),
		TagNames:       r.names("Tags", "Tag", "TagNames"),
		RemoteSiteID:   r.first("RemoteSiteID"),
	}
	return v, nil
}

// scrapeResult is a scraper's raw answer. A field can be a string, a number, an
// object with a Name or Title, or a list of those, depending on how the
// scraper's selectors matched.
type scrapeResult map[string]json.RawMessage

func (r scrapeResult) raw(key string) json.RawMessage {
	if v, ok := r[key]; ok {
		return v
	}
	for k, v := range r {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return nil
}

// first is the first value under the first of the keys that has one.
func (r scrapeResult) first(keys ...string) string {
	for _, k := range keys {
		if vs := values(r.raw(k)); len(vs) > 0 {
			return vs[0]
		}
	}
	return ""
}

// names is the values under the first of the keys that has any. A lone string
// is a list with commas, as Cove reads it.
func (r scrapeResult) names(keys ...string) []string {
	for _, k := range keys {
		raw := r.raw(k)
		var s string
		if json.Unmarshal(raw, &s) != nil {
			if vs := values(raw); len(vs) > 0 {
				return vs
			}
			continue
		}
		var out []string
		for part := range strings.SplitSeq(s, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func (r scrapeResult) all(keys ...string) []string {
	var out []string
	for _, k := range keys {
		out = append(out, values(r.raw(k))...)
	}
	return out
}

func values(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if s = strings.TrimSpace(s); s != "" {
			return []string{s}
		}
		return nil
	}
	var num json.Number
	if raw[0] != 'n' && json.Unmarshal(raw, &num) == nil {
		return []string{num.String()}
	}
	var named struct {
		Name  string `json:"Name"`
		Title string `json:"Title"`
	}
	if raw[0] == '{' && json.Unmarshal(raw, &named) == nil {
		for _, n := range []string{named.Name, named.Title} {
			if n = strings.TrimSpace(n); n != "" {
				return []string{n}
			}
		}
		return nil
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		var out []string
		for _, item := range list {
			out = append(out, values(item)...)
		}
		return out
	}
	return nil
}
