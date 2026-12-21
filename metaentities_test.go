package cove

import (
	"context"
	"testing"
)

func TestMetadataServerEntityRequests(t *testing.T) {
	ctx := context.Background()
	const ep = "https://box.test/graphql"
	c, got := replier(t, 200, `{"id":1,"name":"N","draftId":"d-1","jobId":"j-1"}`)
	list, gotList := replier(t, 200, `[{"endpoint":"https://box.test/graphql","id":"r1","name":"N"}]`)
	cases := []struct {
		do           func() error
		method, path string
		body         string
	}{
		{func() error {
			_, err := c.ImportTagFromMetadataServer(ctx, 1, TagImport{Endpoint: ep, RemoteID: "r1", AlsoOn: []MatchServerRecord{{Endpoint: "https://other.test/graphql", RemoteID: "o1"}}})
			return err
		},
			"POST", "/api/tags/1/metadata-server/import", `{"endpoint":"https://box.test/graphql","tagId":"r1","alsoOn":[{"endpoint":"https://other.test/graphql","remoteId":"o1"}]}`},
		{func() error {
			_, err := c.ImportPerformerFromMetadataServer(ctx, 2, PerformerImport{Endpoint: ep, RemoteID: "r2", FieldStrategies: map[string]MetadataStrategy{"name": MetadataIgnore}})
			return err
		}, "POST", "/api/performers/2/metadata-server/import", `{"endpoint":"https://box.test/graphql","performerId":"r2","fieldStrategies":{"name":"ignore"}}`},
		{func() error {
			_, err := c.ImportStudioFromMetadataServer(ctx, 3, StudioImport{Endpoint: ep, RemoteID: "r3", AlsoOn: []MatchServerRecord{{Endpoint: "https://other.test/graphql", RemoteID: "o3", Confidence: ptr(0.9)}}})
			return err
		}, "POST", "/api/studios/3/metadata-server/import", `{"endpoint":"https://box.test/graphql","studioId":"r3","fieldStrategies":{},"alsoOn":[{"endpoint":"https://other.test/graphql","remoteId":"o3","confidence":0.9}]}`},
		{func() error {
			_, err := c.ImportVideoFromMetadataServer(ctx, 4, VideoImport{Endpoint: ep, RemoteID: "r4", SkipTags: true, MarkOrganized: true, PerformerGenders: []string{}, SameSceneOn: []MatchServerRecord{{Endpoint: "https://other.test/graphql", ServerName: "Other", RemoteID: "o4"}}, ReplacesLinks: []MatchServerRecord{{Endpoint: ep, RemoteID: "old4"}}})
			return err
		}, "POST", "/api/videos/4/metadata-server/import", `{"endpoint":"https://box.test/graphql","fieldStrategies":{},"markOrganized":true,"performerGenders":[],"replacesLinks":[{"endpoint":"https://box.test/graphql","remoteId":"old4"}],"sameSceneOn":[{"endpoint":"https://other.test/graphql","serverName":"Other","remoteId":"o4"}],"setCoverImage":true,"setPerformers":true,"setStudio":true,"setTags":false,"videoId":"r4"}`},
		{func() error { _, err := c.SubmitVideoDraft(ctx, 4, ep); return err }, "POST", "/api/videos/4/metadata-server/submit-draft", `{"endpoint":"https://box.test/graphql"}`},
		{func() error { _, err := c.SubmitTagDraft(ctx, 1, ep); return err }, "POST", "/api/tags/1/metadata-server/submit-draft", `{"endpoint":"https://box.test/graphql"}`},
		{func() error { _, err := c.SubmitPerformerDraft(ctx, 2, ep); return err }, "POST", "/api/performers/2/metadata-server/submit-draft", `{"endpoint":"https://box.test/graphql"}`},
		{func() error { _, err := c.SubmitStudioDraft(ctx, 3, ep); return err }, "POST", "/api/studios/3/metadata-server/submit-draft", `{"endpoint":"https://box.test/graphql"}`},
		{func() error { return c.SubmitVideoFingerprints(ctx, 4, ep) }, "POST", "/api/videos/4/metadata-server/submit-fingerprints", `{"endpoint":"https://box.test/graphql"}`},
		{func() error {
			_, err := c.StartTagMetadataServerBatch(ctx, MetadataServerBatch{Endpoint: ep, IDs: []int{1}, MinConfidence: ptr(80)})
			return err
		}, "POST", "/api/tags/metadata-server/batch-tag", `{"endpoint":"https://box.test/graphql","ids":[1],"minConfidence":80}`},
		{func() error {
			_, err := c.StartPerformerMetadataServerBatch(ctx, MetadataServerBatch{Endpoint: ep, All: true, Criteria: map[string]any{"favorite": true}, Refresh: true})
			return err
		}, "POST", "/api/performers/metadata-server/batch-tag", `{"endpoint":"https://box.test/graphql","selectAll":true,"filter":{"favorite":true},"refreshAlreadyTagged":true}`},
		{func() error {
			_, err := c.StartStudioMetadataServerBatch(ctx, MetadataServerBatch{Endpoint: ep, IDs: []int{3}, SkipParents: true})
			return err
		}, "POST", "/api/studios/metadata-server/batch-tag", `{"createParentStudios":false,"endpoint":"https://box.test/graphql","ids":[3]}`},
	}
	for i, tc := range cases {
		if err := tc.do(); err != nil {
			t.Errorf("%s %s: %v", tc.method, tc.path, err)
		}
		wantReq(t, *got, i, tc.method, tc.path, tc.body)
	}

	listCases := []struct {
		do           func() error
		method, path string
		body         string
	}{
		{func() error {
			_, err := list.SearchTagMetadataServer(ctx, 1, MetadataSearch{Term: "a b", Endpoint: ep})
			return err
		}, "GET", "/api/tags/1/metadata-server/search?endpoint=https%3A%2F%2Fbox.test%2Fgraphql&term=a+b", ""},
		{func() error { _, err := list.SearchPerformerMetadataServer(ctx, 2, MetadataSearch{}); return err }, "GET", "/api/performers/2/metadata-server/search", ""},
		{func() error { _, err := list.SearchStudioMetadataServer(ctx, 3, MetadataSearch{Term: "s"}); return err }, "GET", "/api/studios/3/metadata-server/search?term=s", ""},
		{func() error { _, err := list.FetchMetadataServerTags(ctx, ep, []string{"r1"}); return err }, "POST", "/api/tags/metadata-server/find-by-ids", `{"endpoint":"https://box.test/graphql","ids":["r1"]}`},
		{func() error { _, err := list.FetchMetadataServerPerformers(ctx, ep, []string{"r2"}); return err }, "POST", "/api/performers/metadata-server/find-by-ids", `{"endpoint":"https://box.test/graphql","ids":["r2"]}`},
		{func() error { _, err := list.FetchMetadataServerStudios(ctx, ep, []string{"r3"}); return err }, "POST", "/api/studios/metadata-server/find-by-ids", `{"endpoint":"https://box.test/graphql","ids":["r3"]}`},
	}
	for i, tc := range listCases {
		if err := tc.do(); err != nil {
			t.Errorf("%s %s: %v", tc.method, tc.path, err)
		}
		wantReq(t, *gotList, i, tc.method, tc.path, tc.body)
	}

	n := len(*got)
	for _, err := range []error{
		func() error { _, err := c.SearchTagMetadataServer(ctx, 1, MetadataSearch{Strategy: "x"}); return err }(),
		func() error { _, err := c.ImportTagFromMetadataServer(ctx, 1, TagImport{Endpoint: ep}); return err }(),
		func() error { _, err := c.SubmitTagDraft(ctx, 1, ""); return err }(),
		c.SubmitVideoFingerprints(ctx, 1, ""),
		func() error {
			_, err := c.StartTagMetadataServerBatch(ctx, MetadataServerBatch{Endpoint: ep})
			return err
		}(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Errorf("refused calls sent %d requests", len(*got)-n)
	}
}
