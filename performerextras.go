package cove

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ListOptions pages and orders a list that Cove serves a page at a time.
// Zero fields take Cove's defaults: the first page, a small one whose size
// depends on the list, in its usual order.
type ListOptions struct {
	Query   string // a substring to match
	Page    int    // 1-based
	PerPage int
	Sort    string // Cove's sort key for the list
	Desc    bool
}

func (o ListOptions) values() url.Values {
	v := url.Values{}
	if o.Query != "" {
		v.Set("q", o.Query)
	}
	if o.Page > 0 {
		v.Set("page", strconv.Itoa(o.Page))
	}
	if o.PerPage > 0 {
		v.Set("perPage", strconv.Itoa(o.PerPage))
	}
	if o.Sort != "" {
		v.Set("sort", o.Sort)
	}
	if o.Desc {
		v.Set("direction", "desc")
	}
	return v
}

func withQuery(path string, v url.Values) string {
	if len(v) == 0 {
		return path
	}
	return path + "?" + v.Encode()
}

// PerformerCountry is a country performers are from, with how many.
type PerformerCountry struct {
	Value          string  `json:"value"` // what Performer.Country holds
	Code           *string `json:"code"`
	Name           string  `json:"name"`
	PerformerCount int     `json:"performerCount"`
	// IsCustom marks a value that is not a known country.
	IsCustom bool `json:"isCustom"`
}

// PerformerCountries returns every country a performer is from.
func (c *Client) PerformerCountries(ctx context.Context) ([]PerformerCountry, error) {
	var out []PerformerCountry
	return out, c.do(ctx, http.MethodGet, "/api/performers/countries", nil, &out)
}

// FindPerformersAppearingWith returns one page of the performers who share
// a video with the performer, plus the total. Pages hold at most 250.
func (c *Client) FindPerformersAppearingWith(ctx context.Context, id int, o ListOptions) ([]Performer, int, error) {
	var p page[Performer]
	if err := c.do(ctx, http.MethodGet, withQuery(fmt.Sprintf("/api/performers/%d/appears-with", id), o.values()), nil, &p); err != nil {
		return nil, 0, err
	}
	for i := range p.Items {
		scrubImage(&p.Items[i].ImagePath)
	}
	return p.Items, p.TotalCount, nil
}

// FindPerformerGroups returns one page of the groups the performer appears
// in, plus the total.
func (c *Client) FindPerformerGroups(ctx context.Context, id int, o ListOptions) ([]Group, int, error) {
	var p page[Group]
	if err := c.do(ctx, http.MethodGet, withQuery(fmt.Sprintf("/api/performers/%d/groups", id), o.values()), nil, &p); err != nil {
		return nil, 0, err
	}
	for i := range p.Items {
		p.Items[i].scrub()
	}
	return p.Items, p.TotalCount, nil
}

// PerformerPairings is who a performer works with, and when they work alone.
type PerformerPairings struct {
	PerformerID int `json:"performerId"`
	VideoCount  int `json:"videoCount"`
	// SoloVideoYears counts videos with no one else, by year.
	SoloVideoYears map[string]int  `json:"soloVideoYears"`
	Videos         []PairingVideo  `json:"videos"`
	CoStars        []PairingCoStar `json:"coStars"`
}

// PairingVideo is a video in [PerformerPairings].
type PairingVideo struct {
	ID           int       `json:"id"`
	Title        *string   `json:"title"`
	Date         *string   `json:"date"`
	StudioID     *int      `json:"studioId"`
	StudioName   *string   `json:"studioName"`
	Duration     float64   `json:"duration"`
	Width        int       `json:"width"`
	Height       int       `json:"height"`
	UpdatedAt    time.Time `json:"updatedAt"`
	PerformerIDs []int     `json:"performerIds"`
}

// PairingCoStar is a performer in [PerformerPairings].
type PairingCoStar struct {
	ID             int     `json:"id"`
	Name           string  `json:"name"`
	Disambiguation *string `json:"disambiguation"`
	Gender         *string `json:"gender"`
	Favorite       bool    `json:"favorite"`
	ImagePath      *string `json:"imagePath"`
	VideoCount     *int    `json:"videoCount"`
}

// PerformerPairings returns the performer's videos and co-stars.
func (c *Client) PerformerPairings(ctx context.Context, id int) (*PerformerPairings, error) {
	var p PerformerPairings
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/performers/%d/pairings", id), nil, &p); err != nil {
		return nil, err
	}
	for i := range p.CoStars {
		scrubImage(&p.CoStars[i].ImagePath)
	}
	return &p, nil
}

// PerformerScrape says what to scrape for a performer: a page by URL, or a
// search by Name. With neither, Cove searches by the performer's own name.
type PerformerScrape struct {
	URL  string
	Name string
	// ScraperID picks a scraper; empty lets Cove choose.
	ScraperID         string
	CreateMissingTags bool
}

// MarshalJSON sends Cove's request, which names the kind of input.
func (s PerformerScrape) MarshalJSON() ([]byte, error) {
	kind := "name"
	if s.URL != "" && s.Name == "" {
		kind = "url"
	}
	return json.Marshal(map[string]any{"inputKind": kind, "url": nullable(s.URL), "name": nullable(s.Name),
		"scraperId": nullable(s.ScraperID), "createMissingTags": s.CreateMissingTags})
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ScrapedPerformer is what a scraper read for a performer.
type ScrapedPerformer struct {
	ScraperID      *string  `json:"sourceScraperId,omitempty"`
	Name           *string  `json:"name,omitempty"`
	Disambiguation *string  `json:"disambiguation,omitempty"`
	Gender         *string  `json:"gender,omitempty"`
	Birthdate      *string  `json:"birthdate,omitempty"`
	Country        *string  `json:"country,omitempty"`
	Ethnicity      *string  `json:"ethnicity,omitempty"`
	EyeColor       *string  `json:"eyeColor,omitempty"`
	HairColor      *string  `json:"hairColor,omitempty"`
	HeightCm       *int     `json:"heightCm,omitempty"`
	Weight         *int     `json:"weight,omitempty"`
	Measurements   *string  `json:"measurements,omitempty"`
	Tattoos        *string  `json:"tattoos,omitempty"`
	Piercings      *string  `json:"piercings,omitempty"`
	Details        *string  `json:"details,omitempty"`
	ImageURL       *string  `json:"imageUrl,omitempty"`
	URLs           []string `json:"urls,omitempty"`
	Aliases        []string `json:"aliases,omitempty"`
	TagNames       []string `json:"tagNames,omitempty"`
}

// ScrapePerformer scrapes and applies the result to the performer, merging
// it into what is there, and returns the performer as saved. Nothing found
// gives [ErrNotFound].
func (c *Client) ScrapePerformer(ctx context.Context, id int, s PerformerScrape) (*Performer, error) {
	var p Performer
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/performers/%d/scrape", id), s, &p); err != nil {
		return nil, err
	}
	scrubImage(&p.ImagePath)
	return &p, nil
}

// PreviewPerformerScrape scrapes without changing the performer. Apply the
// result, edited or not, with [Client.ApplyPerformerScrape].
func (c *Client) PreviewPerformerScrape(ctx context.Context, id int, s PerformerScrape) (*ScrapedPerformer, error) {
	var out struct {
		Scraped ScrapedPerformer `json:"scraped"`
	}
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/performers/%d/scrape-preview", id), s, &out); err != nil {
		return nil, err
	}
	return &out.Scraped, nil
}

// ScrapeApply says how [Client.ApplyPerformerScrape] writes a result.
type ScrapeApply struct {
	CreateMissingTags bool `json:"createMissingTags,omitempty"`
	// ReplaceFields names the fields to overwrite; the others are filled
	// only where empty.
	ReplaceFields []string `json:"replaceFields,omitempty"`
	// CollectionModes says, for "urls", "aliases" and "tags", whether the
	// result is merged in (the default) or replaces the list.
	CollectionModes map[string]MetadataStrategy `json:"collectionModes,omitempty"`
}

// ApplyPerformerScrape writes a scrape result to the performer and returns
// it as saved.
func (c *Client) ApplyPerformerScrape(ctx context.Context, id int, scraped ScrapedPerformer, a ScrapeApply) (*Performer, error) {
	body, err := mergeJSON(a, map[string]any{"scraped": scraped})
	if err != nil {
		return nil, err
	}
	var p Performer
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/performers/%d/apply-scraped", id), body, &p); err != nil {
		return nil, err
	}
	scrubImage(&p.ImagePath)
	return &p, nil
}
