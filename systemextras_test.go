package cove

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	ctx := context.Background()
	body := `{"scraping":{"metadataServers":[{"endpoint":"https://box.test/graphql","apiKey":"box-key-1","name":"Box"}]},"databaseCacheMb":2147483647}`
	c, got := replier(t, 200, body)
	cfg := must(c.Config(ctx))(t)
	if n, ok := cfg["databaseCacheMb"].(json.Number); !ok || n.String() != "2147483647" {
		t.Errorf("a number lost its form: %#v", cfg["databaseCacheMb"])
	}
	_ = must(c.SaveConfig(ctx, cfg))(t)
	wantReq(t, *got, 0, "GET", "/api/system/config", "")
	if r := (*got)[1]; r.method != "PUT" || !strings.Contains(string(r.body), "2147483647") {
		t.Errorf("save = %s %s", r.method, r.body)
	}
	if _, err := c.SaveConfig(ctx, Config{}); err == nil {
		t.Error("an empty configuration accepted")
	}
	if !strings.Contains(c.redact("x box-key-1 y"), "[REDACTED]") {
		t.Error("a metadata server key read from the configuration is not scrubbed")
	}
}

func TestScraperRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"valid":false,"status":"unauthorized","Title":"\"T\""}`)
	check := must(c.ValidateMetadataServer(ctx, "https://box.test/graphql", "box-key-2"))(t)
	if check.Valid || check.Status != "unauthorized" {
		t.Errorf("ValidateMetadataServer = %+v", check)
	}
	r := must(c.ScrapeURL(ctx, "site", "video", "https://site.test/v/1"))(t)
	if string(r["Title"]) != `"\"T\""` && len(r["Title"]) == 0 {
		t.Errorf("ScrapeURL = %v", r)
	}
	_, _ = c.ScrapeFragment(ctx, "site", "performer", nil)
	wantReq(t, *got, 0, "POST", "/api/system/metadata-servers/validate", `{"apiKey":"box-key-2","endpoint":"https://box.test/graphql","maxRequestsPerMinute":0,"name":""}`)
	wantReq(t, *got, 1, "POST", "/api/system/scrapers/scrape-url", `{"entityType":"video","scraperId":"site","url":"https://site.test/v/1"}`)
	wantReq(t, *got, 2, "POST", "/api/system/scrapers/scrape-fragment", `{"entityType":"performer","fragment":{},"scraperId":"site"}`)

	l, gotL := replier(t, 200, `[{"id":"site","name":"Site","entityType":"video","supportedScrapes":["url"],"urls":["site.test"],"sourcePath":"/config/scrapers/site.yml"}]`)
	if s := must(l.Scrapers(ctx))(t); len(s) != 1 || s[0].SupportedScrapes[0] != "url" {
		t.Errorf("Scrapers = %+v", s)
	}
	_, _ = l.ReloadScrapers(ctx)
	_, _ = l.MatchScrapers(ctx, "https://site.test/v/1", "")
	_, _ = l.ScrapeName(ctx, "site", "performer", "Example")
	wantReq(t, *gotL, 0, "GET", "/api/system/scrapers", "")
	wantReq(t, *gotL, 1, "POST", "/api/system/scrapers/reload", "")
	wantReq(t, *gotL, 2, "POST", "/api/system/scrapers/match-url", `{"entityType":null,"url":"https://site.test/v/1"}`)
	wantReq(t, *gotL, 3, "POST", "/api/system/scrapers/scrape-name", `{"entityType":"performer","name":"Example","scraperId":"site"}`)
}
