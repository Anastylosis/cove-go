package cove

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Config is Cove's whole configuration as JSON, numbers kept exact. It
// includes the metadata servers' API keys: treat it as a secret. Downloader
// site passwords are write-only and come back empty.
type Config map[string]any

// Config reads Cove's configuration. A token without settings permission gets
// it with paths and credentials blanked.
func (c *Client) Config(ctx context.Context) (Config, error) {
	var raw rawBody
	if err := c.do(ctx, http.MethodGet, "/api/system/config", nil, &raw); err != nil {
		return nil, err
	}
	return c.configSecrets(decodeConfig(raw))
}

// configSecrets remembers the metadata servers' keys and a new password, to
// keep them out of errors.
func (c *Client) configSecrets(cfg Config, err error) (Config, error) {
	if sec, ok := cfg["security"].(map[string]any); ok {
		if pw, ok := sec["newPassword"].(string); ok {
			c.remember(pw)
		}
	}
	scraping, _ := cfg["scraping"].(map[string]any)
	servers, _ := scraping["metadataServers"].([]any)
	for _, s := range servers {
		if m, ok := s.(map[string]any); ok {
			if key, ok := m["apiKey"].(string); ok {
				c.remember(key)
			}
		}
	}
	return cfg, err
}

// SaveConfig writes the whole configuration and returns it as saved. Start from
// [Client.Config]: most fields left out are reset, and **without "security"
// anyone gets in**. "updates" and "fileHealth" are not written: they have
// [Client.SaveUpdateSettings] and [Client.UpdateFileHealthSettings].
func (c *Client) SaveConfig(ctx context.Context, cfg Config) (Config, error) {
	if len(cfg) == 0 {
		return nil, errors.New("cove: an empty configuration would reset everything")
	}
	_, _ = c.configSecrets(cfg, nil)
	var raw rawBody
	if err := c.do(ctx, http.MethodPut, "/api/system/config", cfg, &raw); err != nil {
		return nil, err
	}
	return c.configSecrets(decodeConfig(raw))
}

func decodeConfig(b []byte) (Config, error) {
	var cfg Config
	if err := decodeNumbers(b, (*map[string]any)(&cfg)); err != nil {
		return nil, fmt.Errorf("cove: decode configuration: %w", err)
	}
	return cfg, nil
}

// decodeNumbers keeps the numbers of a map as they are: a float64 rounds
// large ones.
func decodeNumbers(b []byte, out *map[string]any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(out)
}

// MetadataServerCheck is Cove's answer to [Client.ValidateMetadataServer].
type MetadataServerCheck struct {
	Valid    bool    `json:"valid"`
	Status   string  `json:"status"`
	Username *string `json:"username"` // whom the key belongs to there
}

// ValidateMetadataServer has Cove try a metadata server (a stash-box) with an
// API key before it is saved in the configuration. The key goes to Cove and
// on to the server, and is kept out of errors here.
func (c *Client) ValidateMetadataServer(ctx context.Context, endpoint, apiKey string) (*MetadataServerCheck, error) {
	c.remember(apiKey)
	var out MetadataServerCheck
	body := map[string]any{"endpoint": endpoint, "apiKey": apiKey, "name": "", "maxRequestsPerMinute": 0}
	if err := c.do(ctx, http.MethodPost, "/api/system/metadata-servers/validate", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Scraper is one of Cove's scrapers.
type Scraper struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	EntityType Kind   `json:"entityType"`
	// SupportedScrapes are the ways it can scrape: "url", "name",
	// "fragment".
	SupportedScrapes []string `json:"supportedScrapes"`
	URLs             []string `json:"urls"` // the sites it reads
	SourcePath       string   `json:"sourcePath"`
	PreferenceSites  []string `json:"preferenceSites"`
}

// Scrapers returns the scrapers Cove has loaded.
func (c *Client) Scrapers(ctx context.Context) ([]Scraper, error) {
	var out []Scraper
	return out, c.do(ctx, http.MethodGet, "/api/system/scrapers", nil, &out)
}

// ReloadScrapers has Cove read its scraper folders again and returns what it
// loaded.
func (c *Client) ReloadScrapers(ctx context.Context) ([]Scraper, error) {
	var out []Scraper
	return out, c.do(ctx, http.MethodPost, "/api/system/scrapers/reload", nil, &out)
}

// MatchScrapers returns the scrapers that can read pageURL, for one kind of
// entity when kind is set.
func (c *Client) MatchScrapers(ctx context.Context, pageURL string, kind Kind) ([]Scraper, error) {
	var out []Scraper
	return out, c.do(ctx, http.MethodPost, "/api/system/scrapers/match-url", map[string]any{"url": pageURL, "entityType": nullable(string(kind))}, &out)
}

// ScrapeResult is what a scraper read, with the scraper's own field names
// ("Title", "Performers", …), each a string, a list or {"Name"} objects.
type ScrapeResult map[string]json.RawMessage

// ScrapeURL has one scraper read a page as kind and returns what it
// found; nothing found gives [ErrNotFound]. [Client.ScrapeVideoURL] picks
// the scraper and reads the fields for a video.
func (c *Client) ScrapeURL(ctx context.Context, scraperID string, kind Kind, pageURL string) (ScrapeResult, error) {
	var out ScrapeResult
	return out, c.do(ctx, http.MethodPost, "/api/system/scrapers/scrape-url", map[string]string{"scraperId": scraperID, "entityType": string(kind), "url": pageURL}, &out)
}

// ScrapeName has one scraper search by name and returns the candidates.
func (c *Client) ScrapeName(ctx context.Context, scraperID string, kind Kind, name string) ([]ScrapeResult, error) {
	var out []ScrapeResult
	return out, c.do(ctx, http.MethodPost, "/api/system/scrapers/scrape-name", map[string]string{"scraperId": scraperID, "entityType": string(kind), "name": name}, &out)
}

// ScrapeFragment has one scraper complete a partial record, such as a
// candidate from [Client.ScrapeName], and returns the result.
func (c *Client) ScrapeFragment(ctx context.Context, scraperID string, kind Kind, fragment map[string]any) (ScrapeResult, error) {
	if fragment == nil {
		fragment = map[string]any{}
	}
	var out ScrapeResult
	return out, c.do(ctx, http.MethodPost, "/api/system/scrapers/scrape-fragment", map[string]any{"scraperId": scraperID, "entityType": string(kind), "fragment": fragment}, &out)
}
