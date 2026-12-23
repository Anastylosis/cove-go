package cove

import (
	"context"
	"testing"
)

func TestSavedFilterRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":3,"mode":"videos","name":"Mine","findFilter":null,"objectFilter":"{\"organized\":true}","uiOptions":null}`)
	f := must(c.CreateSavedFilter(ctx, SavedFilterCreate{Mode: "videos", Name: "Mine", ObjectFilter: `{"organized":true}`}))(t)
	if f.ID != 3 || *f.ObjectFilter != `{"organized":true}` || f.FindFilter != nil {
		t.Errorf("CreateSavedFilter = %+v", f)
	}
	_ = must(c.GetSavedFilter(ctx, 3))(t)
	_ = must(c.UpdateSavedFilter(ctx, 3, SavedFilterUpdate{Name: ptr("Ours"), UIOptions: ptr("{}")}))(t)
	noErr(t, c.DeleteSavedFilter(ctx, 3))
	for i, w := range []struct{ method, path, body string }{
		{"POST", "/api/savedfilters", `{"mode":"videos","name":"Mine","objectFilter":"{\"organized\":true}"}`},
		{"GET", "/api/savedfilters/3", ""},
		{"PUT", "/api/savedfilters/3", `{"name":"Ours","uiOptions":"{}"}`},
		{"DELETE", "/api/savedfilters/3", ""},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	l, gotL := replier(t, 200, `[{"id":3,"mode":"videos","name":"Mine"}]`)
	if fs := must(l.SavedFilters(ctx, "videos"))(t); len(fs) != 1 {
		t.Errorf("SavedFilters = %+v", fs)
	}
	_ = must(l.SavedFilters(ctx, ""))(t)
	wantReq(t, *gotL, 0, "GET", "/api/savedfilters?mode=videos", "")
	wantReq(t, *gotL, 1, "GET", "/api/savedfilters", "")

	n := len(*got)
	for _, err := range []error{
		func() error { _, err := c.CreateSavedFilter(ctx, SavedFilterCreate{Mode: "videos"}); return err }(),
		func() error { _, err := c.UpdateSavedFilter(ctx, 3, SavedFilterUpdate{Name: ptr(" ")}); return err }(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestScrapeAttemptRequests(t *testing.T) {
	ctx := context.Background()
	const id = "db1da0a1-6792-4695-a993-802cee1d71a3"
	c, got := replier(t, 200, `{"id":"`+id+`","scraperId":"s","entityType":"video","entityId":5,"inputKind":"url","inputJson":"{}","resultJson":"{\"title\":\"T\"}","status":"Success","error":null,"createdAt":"2026-12-20T20:00:37.4480547Z","appliedAt":null,"performers":[{"input":"ana","matchedName":"Ana"}],"tags":[],"studios":[]}`)
	a := must(c.CreateScrapeAttempt(ctx, ScrapeAttemptCreate{ScraperID: "s", EntityType: KindVideo, EntityID: 5, URL: "https://site.test/v/1"}))(t)
	if a.ID != id || a.Status != "Success" || a.CreatedAt.IsZero() || a.AppliedAt != nil {
		t.Errorf("CreateScrapeAttempt = %+v", a)
	}
	_ = must(c.CreateScrapeAttempt(ctx, ScrapeAttemptCreate{ScraperID: "s", EntityType: KindGroup, EntityID: 2, Name: "a title"}))(t)
	_ = must(c.CreateScrapeAttempt(ctx, ScrapeAttemptCreate{ScraperID: "s", EntityType: KindVideo, EntityID: 5, Fragment: map[string]any{"title": "T"}}))(t)
	_ = must(c.GetScrapeAttempt(ctx, id))(t)
	_ = must(c.ApplyScrapeAttempt(ctx, id, ScrapeAttemptApply{}))(t)
	_ = must(c.ApplyScrapeAttempt(ctx, id, ScrapeAttemptApply{ReplaceFields: []string{"title"}, CollectionModes: map[string]CollectionMode{"tags": CollectionReplace},
		SkipCreatingTags: true, CandidateIndex: ptr(1), TagSelections: []ScrapeSelection{{"a", "exclude"}}, LinkedStudioID: 4}))(t)
	r := must(c.ResolveScrapeRelations(ctx, []string{"ana"}, nil, nil))(t)
	if len(r.Performers) != 1 || r.Performers[0].MatchedName != "Ana" {
		t.Errorf("ResolveScrapeRelations = %+v", r)
	}
	for i, w := range []struct{ method, path, body string }{
		{"POST", "/api/scrape-attempts", `{"entityId":5,"entityType":"video","inputKind":"url","scraperId":"s","url":"https://site.test/v/1"}`},
		{"POST", "/api/scrape-attempts", `{"entityId":2,"entityType":"group","inputKind":"name","name":"a title","scraperId":"s"}`},
		{"POST", "/api/scrape-attempts", `{"entityId":5,"entityType":"video","fragment":{"title":"T"},"inputKind":"fragment","scraperId":"s"}`},
		{"GET", "/api/scrape-attempts/" + id, ""},
		{"POST", "/api/scrape-attempts/" + id + "/apply", `{"createMissingPerformers":true,"createMissingStudio":true,"createMissingTags":true}`},
		{"POST", "/api/scrape-attempts/" + id + "/apply", `{"collectionModes":{"tags":"replace"},"createMissingPerformers":true,"createMissingStudio":true,"createMissingTags":false,"linkedStudioId":4,"replaceFields":["title"],"selectedCandidateIndex":1,"tagSelections":[{"name":"a","action":"exclude"}]}`},
		{"POST", "/api/scrape-attempts/resolve-relations", `{"performers":["ana"],"studios":[],"tags":[]}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	l, gotL := replier(t, 200, `[]`)
	_ = must(l.ScrapeAttempts(ctx, KindVideo, 5, 3))(t)
	_ = must(l.ScrapeAttempts(ctx, KindVideo, 5, 0))(t)
	wantReq(t, *gotL, 0, "GET", "/api/scrape-attempts?entityId=5&entityType=video&limit=3", "")
	wantReq(t, *gotL, 1, "GET", "/api/scrape-attempts?entityId=5&entityType=video", "")

	n := len(*got)
	for _, err := range []error{
		func() error {
			_, err := c.CreateScrapeAttempt(ctx, ScrapeAttemptCreate{ScraperID: "s", EntityType: KindVideo, EntityID: 5})
			return err
		}(),
		func() error {
			_, err := c.CreateScrapeAttempt(ctx, ScrapeAttemptCreate{ScraperID: "s", EntityType: KindVideo, EntityID: 5, URL: "u", Name: "n"})
			return err
		}(),
		func() error { _, err := c.GetScrapeAttempt(ctx, ""); return err }(),
		func() error { _, err := c.ApplyScrapeAttempt(ctx, "", ScrapeAttemptApply{}); return err }(),
		second(c.ApplyScrapeAttempt(ctx, id, ScrapeAttemptApply{CollectionModes: map[string]CollectionMode{"tags": "overwrite"}})),
		second(c.ApplyScrapeAttempt(ctx, id, ScrapeAttemptApply{TagSelections: []ScrapeSelection{{"a", "skip"}}})),
		second(c.ApplyPerformerScrape(ctx, 1, ScrapedPerformer{}, ScrapeApply{CollectionModes: map[string]CollectionMode{"tags": "overwrite"}})),
		second(c.ImportVideoFromMetadataServer(ctx, 1, VideoImport{Endpoint: "e", RemoteID: "r", TagOverrides: []EntityOverride{{Name: "a", Action: "exclude"}}})),
		second(c.CreateContentRule(ctx, ContentRuleCreate{RoleID: 4, EntityKind: KindVideo, Effect: EffectDeny, ScopeKind: ScopeTag, AppliesTo: AppliesToRead})),
		second(c.UpdateContentRule(ctx, 4, ContentRuleUpdate{ScopeKind: ptr(ScopeStudio)})),
		second(c.UpdateContentRule(ctx, 4, ContentRuleUpdate{ScopeValue: ptr("")})),
		second(c.UpdateContentRule(ctx, 4, ContentRuleUpdate{ScopeValue: ptr("{ }")})),
		second(c.CreateAccessOverride(ctx, AccessOverrideCreate{RoleID: 4, EntityKind: KindVideo, Effect: EffectDeny, AppliesTo: AppliesToAll})),
		second(c.FixFileHealthIssues(ctx, FixReprobe, make([]int64, 50001)...)),
		second(c.CreateCustomField(ctx, CustomFieldCreate{Label: "L", Type: "integer"})),
		second(c.CreateCustomField(ctx, CustomFieldCreate{Label: "L", Type: CustomFieldTypeText, EntityTypes: []Kind{KindSegment}})),
		second(c.UpdateCustomField(ctx, 1, CustomFieldUpdate{Type: ptr(CustomFieldType("bool"))})),
		second(c.ReplaceCustomFields(ctx, []CustomFieldDefinition{{ID: 1, CustomFieldCreate: CustomFieldCreate{Label: "L"}}})),
		second(c.StartFingerprintSync(ctx, " ", "key")),
		second(c.StartClean(ctx, CleanOptions{Paths: []string{"\u00a0"}})),
		second(c.StartClean(ctx, CleanOptions{Paths: []string{"\u3000/\v"}})),
		func() error { _, err := c.ScrapeAttempts(ctx, "", 5, 0); return err }(),
		func() error { _, err := c.ResolveScrapeRelations(ctx, nil, nil, nil); return err }(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}
