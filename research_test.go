package cove

import (
	"context"
	"fmt"
	"testing"
)

func TestResearchRequests(t *testing.T) {
	ctx := context.Background()
	const ep = "https://box.test/graphql"
	c, got := replier(t, 200, `{"threshold":0.8,"candidates":[{"endpoint":"https://box.test/graphql","id":"r1","name":"N","confidence":0.91,"signals":[{"key":"name","label":"Name","weight":0.5}],"rejected":false,"alsoOn":[{"endpoint":"https://other.test/graphql","serverName":"Other","remoteId":"o1","confidence":0.9}]}],"sourceErrors":[{"source":"Other","message":"down"}],"jobId":"j-1","runId":"run-1","itemCount":2}`)

	p := must(c.ResearchTag(ctx, 1, ResearchQuery{}))(t)
	if p.Threshold != 0.8 || len(p.Candidates) != 1 || *p.Candidates[0].Confidence != 0.91 || p.Candidates[0].Signals[0].Weight != 0.5 ||
		p.Candidates[0].AlsoOn[0].RemoteID != "o1" || p.SourceErrors[0].Message != "down" {
		t.Errorf("ResearchTag = %+v", p)
	}
	_ = must(c.ResearchVideo(ctx, 4, ResearchQuery{Term: "a b", Endpoints: []string{ep, "https://other.test/graphql"}}))(t)
	_ = must(c.ResearchPerformer(ctx, 2, ResearchQuery{Endpoints: []string{ep}}))(t)
	_ = must(c.ResearchStudio(ctx, 3, ResearchQuery{Term: "x"}))(t)
	noErr(t, c.RejectMatch(ctx, KindVideo, 4, ep, "r4"))
	noErr(t, c.RejectMatch(ctx, KindTag, 1, ep, "r1"))
	noErr(t, c.RejectMatch(ctx, KindPerformer, 2, ep, "r2"))
	noErr(t, c.RejectMatch(ctx, KindStudio, 3, ep, "r3"))
	noErr(t, c.RestoreMatch(ctx, KindVideo, 4, ep, "r4"))
	noErr(t, c.RestoreMatch(ctx, KindTag, 1, ep, "r1"))
	noErr(t, c.RestoreMatch(ctx, KindPerformer, 2, ep, "r2"))
	noErr(t, c.RestoreMatch(ctx, KindStudio, 3, ep, "r3"))
	run := must(c.StartTagResearch(ctx, MetadataServerBatch{IDs: []int{1, 2}, Sources: []string{ep}, MinConfidence: ptr(90)}))(t)
	if run.JobID != "j-1" || run.RunID != "run-1" || run.ItemCount != 2 {
		t.Errorf("StartTagResearch = %+v", run)
	}
	_ = must(c.StartPerformerResearch(ctx, MetadataServerBatch{Endpoint: ep, All: true, Criteria: map[string]any{"favorite": true}}))(t)
	_ = must(c.StartStudioResearch(ctx, MetadataServerBatch{IDs: []int{3}, Refresh: true, SkipParents: true}))(t)

	rej := `{"endpoint":"https://box.test/graphql","remoteId":"%s"}`
	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/tags/1/research", ""},
		{"GET", "/api/videos/4/research?endpoint=https%3A%2F%2Fbox.test%2Fgraphql&endpoint=https%3A%2F%2Fother.test%2Fgraphql&term=a+b", ""},
		{"GET", "/api/performers/2/research?endpoint=https%3A%2F%2Fbox.test%2Fgraphql", ""},
		{"GET", "/api/studios/3/research?term=x", ""},
		{"POST", "/api/videos/4/match-rejections", fmt.Sprintf(rej, "r4")},
		{"POST", "/api/tags/1/match-rejections", fmt.Sprintf(rej, "r1")},
		{"POST", "/api/performers/2/match-rejections", fmt.Sprintf(rej, "r2")},
		{"POST", "/api/studios/3/match-rejections", fmt.Sprintf(rej, "r3")},
		{"DELETE", "/api/videos/4/match-rejections?endpoint=https%3A%2F%2Fbox.test%2Fgraphql&remoteId=r4", ""},
		{"DELETE", "/api/tags/1/match-rejections?endpoint=https%3A%2F%2Fbox.test%2Fgraphql&remoteId=r1", ""},
		{"DELETE", "/api/performers/2/match-rejections?endpoint=https%3A%2F%2Fbox.test%2Fgraphql&remoteId=r2", ""},
		{"DELETE", "/api/studios/3/match-rejections?endpoint=https%3A%2F%2Fbox.test%2Fgraphql&remoteId=r3", ""},
		{"POST", "/api/tags/research", `{"endpoint":"","ids":[1,2],"minConfidence":90,"sources":["https://box.test/graphql"]}`},
		{"POST", "/api/performers/research", `{"endpoint":"https://box.test/graphql","selectAll":true,"filter":{"favorite":true}}`},
		{"POST", "/api/studios/research", `{"createParentStudios":false,"endpoint":"","ids":[3],"refreshAlreadyTagged":true}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	n := len(*got)
	for _, err := range []error{
		c.RejectMatch(ctx, KindImage, 1, ep, "r"),
		c.RejectMatch(ctx, KindTag, 1, "", "r"),
		c.RestoreMatch(ctx, KindTag, 1, ep, ""),
		func() error { _, err := c.GetMatchResult(ctx, KindGallery, 1); return err }(),
		func() error { _, err := c.StartTagResearch(ctx, MetadataServerBatch{Endpoint: ep}); return err }(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestGetMatchResult(t *testing.T) {
	ctx := context.Background()
	v, gotV := replier(t, 200, `{"videoId":4,"runId":"run-1","evaluatedAt":"2026-01-02T03:04:05Z","outcome":"BelowThreshold","bestConfidence":0.6,"threshold":0.8,"candidates":[{"endpoint":"https://box.test/graphql","sourceName":"Box","id":"r4","title":"T","studioName":"S","date":"2026-01-01","confidence":0.6,"signals":[]}],"appliedSource":null,"appliedRemoteId":null,"error":null}`)
	r := must(v.GetMatchResult(ctx, KindVideo, 4))(t)
	if r.Kind != KindVideo || r.ID != 4 || r.Outcome != MatchBelowThreshold || *r.BestConfidence != 0.6 || *r.Candidates[0].Title != "T" || r.EvaluatedAt.IsZero() {
		t.Errorf("video match result = %+v", r)
	}
	wantReq(t, *gotV, 0, "GET", "/api/videos/4/match-result", "")

	e, gotE := replier(t, 200, `{"entityType":"performer","entityId":2,"runId":"run-2","evaluatedAt":"2026-01-02T03:04:05Z","outcome":"Applied","bestConfidence":0.95,"threshold":0.8,"candidates":[{"endpoint":"https://box.test/graphql","sourceName":"Box","id":"r2","name":"N","disambiguation":"d","confidence":0.95,"signals":[]}],"appliedSource":"https://box.test/graphql","appliedRemoteId":"r2","error":null}`)
	r = must(e.GetMatchResult(ctx, KindPerformer, 2))(t)
	if r.Outcome != MatchApplied || r.Candidates[0].Name != "N" || *r.AppliedRemoteID != "r2" {
		t.Errorf("performer match result = %+v", r)
	}
	_, _ = e.GetMatchResult(ctx, KindTag, 1)
	_, _ = e.GetMatchResult(ctx, KindStudio, 3)
	wantReq(t, *gotE, 0, "GET", "/api/performers/2/match-result", "")
	wantReq(t, *gotE, 1, "GET", "/api/tags/1/match-result", "")
	wantReq(t, *gotE, 2, "GET", "/api/studios/3/match-result", "")

	none, _ := replier(t, 204, "")
	if r, err := none.GetMatchResult(ctx, KindTag, 1); r != nil || err != nil {
		t.Errorf("not researched = %+v, %v", r, err)
	}
}
