package cove

import (
	"context"
	"strings"
	"testing"
)

func TestTagExtras(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"items":[{"id":1,"name":"a","imagePath":"/api/tags/1/image?access_token=tok-secret","parentIds":[],"childIds":[2]}],"links":[{"sourceId":1,"targetId":2}],"totalCount":1}`)
	g, err := c.TagGraph(ctx, map[string]any{"favorite": true})
	if err != nil || len(g.Nodes) != 1 || g.Links[0].Target != 2 || strings.Contains(*g.Nodes[0].ImagePath, "tok-secret") {
		t.Errorf("TagGraph = %+v, %v", g, err)
	}
	_, _ = c.TagGraph(ctx, nil)
	wantReq(t, *got, 0, "POST", "/api/tags/graph", `{"findFilter":{"perPage":5000},"objectFilter":{"favorite":true}}`)
	wantReq(t, *got, 1, "POST", "/api/tags/graph", `{"findFilter":{"perPage":5000}}`)

	l, gotL := replier(t, 200, `[]`)
	_, _ = l.TagSegments(ctx, 4, 10)
	_, _ = l.TagSegments(ctx, 4, 0)
	_, _ = l.SegmentTitles(ctx, "intro", true)
	_, _ = l.SegmentTitles(ctx, "", false)
	wantReq(t, *gotL, 0, "GET", "/api/tags/4/segments?count=10", "")
	wantReq(t, *gotL, 1, "GET", "/api/tags/4/segments", "")
	wantReq(t, *gotL, 2, "GET", "/api/tags/segment-titles?q=intro&sort=count", "")
	wantReq(t, *gotL, 3, "GET", "/api/tags/segment-titles", "")
}

func TestPerformerExtras(t *testing.T) {
	ctx := context.Background()
	l, gotL := replier(t, 200, `[{"value":"XX","name":"Example","performerCount":2,"isCustom":true}]`)
	cs, err := l.PerformerCountries(ctx)
	if err != nil || len(cs) != 1 || !cs[0].IsCustom {
		t.Errorf("PerformerCountries = %+v, %v", cs, err)
	}
	wantReq(t, *gotL, 0, "GET", "/api/performers/countries", "")

	pg, gotP := replier(t, 200, `{"totalCount":3,"items":[{"id":7,"name":"P","imagePath":"/x?access_token=tok-secret","frontImagePath":"/y?access_token=tok-secret"}]}`)
	ps, total, err := pg.FindPerformersAppearingWith(ctx, 2, ListOptions{Query: "a", Page: 2, PerPage: 50, Sort: "name", Desc: true})
	if err != nil || total != 3 || strings.Contains(*ps[0].ImagePath, "tok-secret") {
		t.Errorf("FindPerformersAppearingWith = %+v, %d, %v", ps, total, err)
	}
	gs, _, err := pg.FindPerformerGroups(ctx, 2, ListOptions{})
	if err != nil || strings.Contains(*gs[0].FrontImagePath, "tok-secret") {
		t.Errorf("FindPerformerGroups = %+v, %v", gs, err)
	}
	wantReq(t, *gotP, 0, "GET", "/api/performers/2/appears-with?direction=desc&page=2&perPage=50&q=a&sort=name", "")
	wantReq(t, *gotP, 1, "GET", "/api/performers/2/groups?page=1&perPage=250", "")

	pr, gotR := replier(t, 200, `{"performerId":2,"videoCount":4,"soloVideoYears":{"2020":1},"videos":[],"coStars":[{"id":3,"name":"C","favorite":false,"imagePath":"/z?access_token=tok-secret"}]}`)
	p, err := pr.PerformerPairings(ctx, 2)
	if err != nil || p.SoloVideoYears["2020"] != 1 || strings.Contains(*p.CoStars[0].ImagePath, "tok-secret") {
		t.Errorf("PerformerPairings = %+v, %v", p, err)
	}
	wantReq(t, *gotR, 0, "GET", "/api/performers/2/pairings", "")

	sc, gotS := replier(t, 200, `{"id":2,"name":"P","scraped":{"name":"Scraped","tagNames":["t"]}}`)
	_, _ = sc.ScrapePerformer(ctx, 2, PerformerScrape{URL: "https://performer.test/p"})
	_, _ = sc.ScrapePerformer(ctx, 2, PerformerScrape{Name: "P", ScraperID: "s1", CreateMissingTags: true})
	prev, err := sc.PreviewPerformerScrape(ctx, 2, PerformerScrape{})
	if err != nil || prev.Name == nil || *prev.Name != "Scraped" {
		t.Errorf("PreviewPerformerScrape = %+v, %v", prev, err)
	}
	name := "Edited"
	_, _ = sc.ApplyPerformerScrape(ctx, 2, ScrapedPerformer{Name: &name}, ScrapeApply{ReplaceFields: []string{"name"}, CollectionModes: map[string]CollectionMode{"tags": CollectionReplace}})
	wantReq(t, *gotS, 0, "POST", "/api/performers/2/scrape", `{"createMissingTags":false,"inputKind":"url","name":null,"scraperId":null,"url":"https://performer.test/p"}`)
	wantReq(t, *gotS, 1, "POST", "/api/performers/2/scrape", `{"createMissingTags":true,"inputKind":"name","name":"P","scraperId":"s1","url":null}`)
	wantReq(t, *gotS, 2, "POST", "/api/performers/2/scrape-preview", `{"createMissingTags":false,"inputKind":"name","name":null,"scraperId":null,"url":null}`)
	wantReq(t, *gotS, 3, "POST", "/api/performers/2/apply-scraped", `{"collectionModes":{"tags":"replace"},"createMissingTags":true,"replaceFields":["name"],"scraped":{"name":"Edited"}}`)
}
