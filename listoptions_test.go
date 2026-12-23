package cove

import (
	"context"
	"net/http"
	"testing"
)

func TestListOptions(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"items":[],"totalCount":0}`)
	_ = third(c.FindTags(ctx, TagFilter{}, ListOptions{Page: 3, PerPage: 5, Sort: "name", Desc: true, Query: "a b"}))
	_ = third(c.FindTags(ctx, TagFilter{}, ListOptions{}))
	_ = third(c.FindImages(ctx, ImageFilter{}, ListOptions{Sort: "random", Seed: 7}))
	_ = third(c.FindVideos(ctx, VideoFilter{}, ListOptions{Sort: "random", Seed: 7}))
	_ = third(c.FindVideos(ctx, VideoFilter{}, ListOptions{Sort: "random"}))
	_ = third(c.FindPerformerGroups(ctx, 2, ListOptions{}))
	_ = third(c.FindPerformerGroups(ctx, 2, ListOptions{Sort: "name"}))
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/tags/find", `{"findFilter":{"q":"a b","page":3,"perPage":5,"sort":"name","direction":"desc"},"objectFilter":{}}`},
		{"POST", "/api/tags/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"created_at","direction":"asc"},"objectFilter":{}}`},
		{"POST", "/api/images/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"random","direction":"asc","seed":7},"objectFilter":{}}`},
		{"POST", "/api/videos/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"random","direction":"asc","seed":7},"objectFilter":{}}`},
		{"POST", "/api/videos/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"random","direction":"asc"},"objectFilter":{}}`},
		{"GET", "/api/performers/2/groups?page=1&perPage=250", ""},
		{"GET", "/api/performers/2/groups?direction=asc&page=1&perPage=250&sort=name", ""},
	})
}

func TestListOptionsRefusals(t *testing.T) {
	ctx := context.Background()
	c := serve(t, func(_ http.ResponseWriter, r *http.Request) { t.Errorf("sent %s", r.URL) })
	for name, err := range map[string]error{
		"negative page":      third(c.FindVideos(ctx, VideoFilter{}, ListOptions{Page: -1})),
		"negative size":      third(c.FindGroups(ctx, GroupFilter{}, ListOptions{PerPage: -1})),
		"too many":           third(c.FindTags(ctx, TagFilter{}, ListOptions{PerPage: MaxPerPage + 1})),
		"too many ai runs":   third(c.FindAIRuns(ctx, AIRunFilter{}, ListOptions{PerPage: 251})),
		"too many spans":     second(c.FindSpans(ctx, SpanSearch{}, ListOptions{PerPage: 101})),
		"blank query":        third(c.FindVideos(ctx, VideoFilter{}, ListOptions{Query: " "})),
		"blank sort":         third(c.FindVideos(ctx, VideoFilter{}, ListOptions{Sort: " "})),
		"seed without use":   third(c.FindVideos(ctx, VideoFilter{}, ListOptions{Seed: 1})),
		"random groups":      third(c.FindPerformerGroups(ctx, 1, ListOptions{Sort: "random"})),
		"random items":       third(c.FindGroupItems(ctx, 1, ListOptions{Sort: "random", Seed: 5})),
		"random review":      third(c.PerformerFaceReview(ctx, 1, FaceReviewReady, FaceReviewFilter{}, ListOptions{Sort: "random", Seed: 5})),
		"review backwards":   third(c.PerformerFaceReview(ctx, 1, FaceReviewReady, FaceReviewFilter{}, ListOptions{Desc: true})),
		"together backwards": third(c.FindPerformersAppearingWith(ctx, 1, ListOptions{Desc: true})),
		"query of spans":     second(c.FindSpans(ctx, SpanSearch{}, ListOptions{Query: "a"})),
		"query of issues":    third(c.FileHealthIssues(ctx, FileHealthFilter{}, ListOptions{Query: "a"})),
		"order of issues":    third(c.FileHealthIssues(ctx, FileHealthFilter{}, ListOptions{Sort: "size"})),
		"issues backwards":   third(c.FileHealthIssues(ctx, FileHealthFilter{}, ListOptions{Desc: true})),
		"order of ai runs":   third(c.FindAIRuns(ctx, AIRunFilter{}, ListOptions{Sort: "id"})),
		"ai runs backwards":  third(c.FindAIRuns(ctx, AIRunFilter{}, ListOptions{Desc: true})),
		"query of audit":     third(c.AuditEvents(ctx, AuditFilter{}, ListOptions{Query: "a"})),
		"registry backwards": third(c.SearchRegistry(ctx, RegistrySearch{}, ListOptions{Desc: true})),
	} {
		if err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}
