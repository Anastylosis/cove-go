//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestIntegrationSavedFilters(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	f := must(c.CreateSavedFilter(ctx, SavedFilterCreate{Mode: "videos", Name: name, ObjectFilter: `{"organized":{"value":true}}`}))(t)
	t.Cleanup(func() { _ = c.DeleteSavedFilter(context.Background(), f.ID) })
	if f.Mode != "videos" || f.Name != name || f.ObjectFilter == nil {
		t.Errorf("created filter = %+v", f)
	}
	if _, err := c.CreateSavedFilter(ctx, SavedFilterCreate{Mode: "videos", Name: name}); !errors.Is(err, ErrConflict) {
		t.Errorf("a name twice = %v", err)
	}
	var he *HTTPError
	if _, err := c.CreateSavedFilter(ctx, SavedFilterCreate{Mode: "nothing", Name: name}); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("an unknown mode = %v", err)
	}
	u := must(c.UpdateSavedFilter(ctx, f.ID, SavedFilterUpdate{Name: ptr(name + " 2"), UIOptions: ptr(`{"zoom":1}`)}))(t)
	if u.Name != name+" 2" || u.UIOptions == nil || u.ObjectFilter == nil || !strings.Contains(*u.ObjectFilter, "organized") {
		t.Errorf("updated filter = %+v", u)
	}
	if got := must(c.GetSavedFilter(ctx, f.ID))(t); got.Name != u.Name {
		t.Errorf("read filter = %+v", got)
	}
	found := false
	for _, x := range must(c.SavedFilters(ctx, "videos"))(t) {
		found = found || x.ID == f.ID
	}
	if !found {
		t.Error("the filter is not listed")
	}
	noErr(t, c.DeleteSavedFilter(ctx, f.ID))
	if _, err := c.GetSavedFilter(ctx, f.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted filter = %v", err)
	}
}

func TestIntegrationScrapeAttempts(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	vs, _, err := c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 1})
	if err != nil || len(vs) == 0 {
		t.Fatalf("a rig video: %v, %v", vs, err)
	}
	a := must(c.CreateScrapeAttempt(ctx, ScrapeAttemptCreate{ScraperID: "cove-go-none", EntityType: KindVideo, EntityID: vs[0].ID, URL: "https://site.test/v/1"}))(t)
	if a.Status != "NoMatch" || a.InputKind != "url" || a.EntitySnapshotJSON == nil {
		t.Errorf("attempt = %+v", a)
	}
	got := must(c.GetScrapeAttempt(ctx, a.ID))(t)
	if got.ID != a.ID || got.CreatedAt.IsZero() {
		t.Errorf("read attempt = %+v", got)
	}
	if l := must(c.ScrapeAttempts(ctx, KindVideo, vs[0].ID, 5))(t); len(l) == 0 || l[0].ID != a.ID {
		t.Errorf("attempts = %+v", l)
	}
	var he *HTTPError
	// Cove does not catch the error: 500.
	if _, err := c.ApplyScrapeAttempt(ctx, a.ID, ScrapeAttemptApply{}); !errors.As(err, &he) || he.StatusCode != 500 {
		t.Errorf("applying an attempt with no result = %v", err)
	}
	if _, err := c.GetScrapeAttempt(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing attempt = %v", err)
	}
	if _, err := c.CreateScrapeAttempt(ctx, ScrapeAttemptCreate{ScraperID: "x", EntityType: KindPerformer, EntityID: 1, Name: "n"}); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("an attempt for a performer = %v", err)
	}

	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name, Aliases: []string{name + "-alias"}}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	r := must(c.ResolveScrapeRelations(ctx, nil, []string{name + "-alias", "cove-go-nothing"}, nil))(t)
	if len(r.Tags) != 1 || r.Tags[0].MatchedName != name || r.Tags[0].Input != name+"-alias" {
		t.Errorf("relations = %+v", r)
	}
}
