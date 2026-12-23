package cove

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestSegmentRequests(t *testing.T) {
	ctx := context.Background()
	const seg = `{"id":3,"hostType":"video","hostId":7,"startSec":1,"endSec":2.5,"tagId":4,"kind":"k","refId":9,"payload":{"a":1},"sourceKey":"user","title":"T","confidence":0.5,"items":[{"id":3}],"totalCount":1,"count":2,"duration":3.5}`
	c, got := replier(t, 200, seg)
	s := must(c.GetSegment(ctx, 3))(t)
	if s.HostID != 7 || *s.EndSec != 2.5 || *s.RefID != 9 || string(s.Payload) != `{"a":1}` {
		t.Errorf("GetSegment = %+v", s)
	}
	_ = must(c.GetVideoSegment(ctx, 7, 3))(t)
	_ = must(c.CreateSegment(ctx, 7, SegmentCreate{StartSec: 0, EndSec: ptr(2.0), Kind: "tag", TagID: 4, Payload: json.RawMessage(`{"a":1}`)}))(t)
	noErr(t, c.DeleteSegment(ctx, 7, 3))
	its, total, err := c.FindSegments(ctx, SegmentFilter{TitleIncludes: "t", Kind: "k", SourceKey: "user", VideoIDs: []int{7}, TagIDs: []int{4}, PerformerIDs: []int{5},
		Criteria: map[string]any{"tagged": true}}, ListOptions{PerPage: 10})
	if err != nil || total != 1 || len(its) != 1 {
		t.Errorf("FindSegments = %v, %d, %v", its, total, err)
	}
	if all := must(c.FindAllSegments(ctx, SegmentFilter{}))(t); len(all) != 1 {
		t.Errorf("FindAllSegments = %+v", all)
	}
	if tot := must(c.SegmentTotals(ctx, SegmentFilter{}))(t); tot.Count != 2 || tot.DurationSec != 3.5 {
		t.Errorf("SegmentTotals = %+v", tot)
	}
	if n := must(c.RemoveTagFromSegments(ctx, 4, []int{3, 2}))(t); n != 2 {
		t.Errorf("RemoveSegmentTag = %d", n)
	}
	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/segments/3", ""},
		{"GET", "/api/videos/7/segments/3", ""},
		{"POST", "/api/videos/7/segments", `{"startSec":0,"endSec":2,"tagId":4,"kind":"tag","payload":{"a":1}}`},
		{"DELETE", "/api/videos/7/segments/3", ""},
		{"POST", "/api/segments/find", `{"findFilter":{"page":1,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":{"kindCriterion":{"value":"k","modifier":"equals"},"performersCriterion":{"value":[5],"modifier":"includes"},"sourceKeyCriterion":{"value":"user","modifier":"equals"},"tagged":true,"tagsCriterion":{"value":[4],"modifier":"includes"},"titleCriterion":{"value":"t","modifier":"includes"},"videosCriterion":{"value":[7],"modifier":"includes"}}}`},
		{"POST", "/api/segments/find", ""},
		{"POST", "/api/segments/aggregate", ""},
		{"POST", "/api/segments/bulk/remove-tag", `{"ids":[3,2],"tagId":4}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	l, gotL := replier(t, 200, `[{"id":3,"value":"k","count":2}]`)
	if ss := must(l.VideoSegments(ctx, 7))(t); len(ss) != 1 || ss[0].ID != 3 {
		t.Errorf("VideoSegments = %+v", ss)
	}
	if ks := must(l.SegmentKinds(ctx))(t); ks[0].Value != "k" || ks[0].Count != 2 {
		t.Errorf("SegmentKinds = %+v", ks)
	}
	_ = must(l.SegmentSources(ctx))(t)
	wantReq(t, *gotL, 0, "GET", "/api/videos/7/segments", "")
	wantReq(t, *gotL, 1, "GET", "/api/segments/kinds/distinct", "")
	wantReq(t, *gotL, 2, "GET", "/api/segments/source-keys/distinct", "")
}

// Cove replaces a segment whole, so an update must send back what it read.
func TestSegmentUpdateKeepsTheRest(t *testing.T) {
	ctx := context.Background()
	var puts []string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			puts = append(puts, string(b))
		}
		_, _ = w.Write([]byte(`{"id":3,"hostType":"video","hostId":7,"startSec":1,"endSec":2.5,"tagId":4,"kind":"k","refId":9,"payload":{"a":1},"sourceKey":"ai","sourceRunId":"r","title":"T","confidence":0.5,"colorHint":"red"}`))
	})
	_ = must(c.UpdateSegment(ctx, 7, 3, SegmentUpdate{StartSec: ptr(0.0), Title: ptr("U")}))(t)
	_ = must(c.ClearSegmentFields(ctx, 7, 3, SegmentFieldEnd, SegmentFieldTag, SegmentFieldPayload))(t)
	_ = must(c.UpdateSegment(ctx, 7, 3, SegmentUpdate{EndSec: ptr(4.0), TagID: ptr(5), Kind: ptr("l"), RefID: ptr(int64(8)), Payload: json.RawMessage(`[]`),
		SourceKey: ptr("user"), SourceRunID: ptr("q"), Confidence: ptr(1.0), ColorHint: ptr("blue")}))(t)
	_ = must(c.ClearSegmentFields(ctx, 7, 3, SegmentFieldTitle, SegmentFieldKind, SegmentFieldRef, SegmentFieldSourceRunID, SegmentFieldConfidence, SegmentFieldColorHint))(t)
	want := []string{
		`{"startSec":0,"endSec":2.5,"tagId":4,"kind":"k","refId":9,"payload":{"a":1},"sourceKey":"ai","sourceRunId":"r","confidence":0.5,"title":"U","colorHint":"red"}`,
		`{"startSec":1,"endSec":null,"tagId":null,"kind":"k","refId":9,"sourceKey":"ai","sourceRunId":"r","confidence":0.5,"title":"T","colorHint":"red"}`,
		`{"startSec":1,"endSec":4,"tagId":5,"kind":"l","refId":8,"payload":[],"sourceKey":"user","sourceRunId":"q","confidence":1,"title":"T","colorHint":"blue"}`,
		`{"startSec":1,"endSec":2.5,"tagId":4,"kind":null,"refId":null,"payload":{"a":1},"sourceKey":"ai","sourceRunId":null,"confidence":null,"title":null,"colorHint":null}`,
	}
	for i := range want {
		if i >= len(puts) || puts[i] != want[i] {
			t.Errorf("put %d = %v\nwant %s", i, puts, want[i])
		}
	}
	for i, err := range []error{
		func() error { _, err := c.UpdateSegment(ctx, 7, 3, SegmentUpdate{Kind: ptr("")}); return err }(),
		func() error { _, err := c.ClearSegmentFields(ctx, 7, 3, "startSec"); return err }(),
		func() error { _, err := c.RemoveTagFromSegments(ctx, 4, nil); return err }(),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(puts) != len(want) {
		t.Error("refused calls sent requests")
	}
}

func TestSpanRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"spans":[{"spanKey":"k:1","startSec":1,"endSec":2,"segmentIds":[3]}],"profileId":1,"span":{"spanKey":"k:1"},"intervals":[{"startSec":1,"endSec":2}],
"items":[{"span":{"spanKey":"k:1"},"videoId":7,"reference":{"performerId":5}}],"totalCount":4,"hasMore":true,"duration":9.5}`)
	if s := must(c.VideoSpans(ctx, 7, 0))(t); len(s.Spans) != 1 || s.Spans[0].Key != "k:1" || s.ProfileID != 1 {
		t.Errorf("VideoSpans = %+v", s)
	}
	_ = must(c.VideoSpans(ctx, 7, 2))(t)
	if d := must(c.GetSpan(ctx, 7, "k:1", 2))(t); len(d.Intervals) != 1 {
		t.Errorf("GetSpan = %+v", d)
	}
	q := SpanQuery{Operator: SpanIntersection, Operands: []SpanOperand{{Kind: "face", RefIDs: []int64{9}}, {TagIDs: []int{4}, MinConfidence: ptr(0.5)}}, MergeGapSec: ptr(0.0)}
	const qj = `"mergeGapSec":0,"operands":[{"kind":"face","refIds":[9]},{"tagIds":[4],"minConfidence":0.5}],"operator":"intersection"`
	if s := must(c.QueryVideoSpans(ctx, 7, 2, q))(t); len(s) != 1 {
		t.Errorf("QueryVideoSpans = %+v", s)
	}
	p := must(c.FindSpans(ctx, SpanSearch{ProfileID: 2, Derived: &q, TagIDs: []int{4}, Criteria: map[string]any{"title": "x"}}, ListOptions{Page: 2, PerPage: 5, Sort: "duration", Desc: true}))(t)
	if len(p.Items) != 1 || p.TotalCount != 4 || !p.HasMore || *p.Items[0].Reference.PerformerID != 5 {
		t.Errorf("FindSpans = %+v", p)
	}
	_ = must(c.FindSpans(ctx, SpanSearch{}, ListOptions{}))(t)
	_ = must(c.FindSpans(ctx, SpanSearch{}, ListOptions{Sort: "random", Seed: 7}))(t)
	if n := must(c.CountSpans(ctx, SpanSearch{Kind: "tag"}))(t); n.Count != 4 || n.DurationSec != 9.5 {
		t.Errorf("CountSpans = %+v", n)
	}
	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/videos/7/segments/spans", ""},
		{"GET", "/api/videos/7/segments/spans?profile=2", ""},
		{"GET", "/api/videos/7/spans/k:1?profile=2", ""},
		{"POST", "/api/videos/7/segments/spans/query", `{` + qj + `,"profile":2}`},
		{"POST", "/api/segments/spans/search", `{"derivedQuery":{"operator":"intersection","operands":[{"kind":"face","refIds":[9]},{"tagIds":[4],"minConfidence":0.5}],"mergeGapSec":0},"direction":"desc","page":2,"perPage":5,"profile":2,"sort":"duration","tagIds":[4],"title":"x"}`},
		{"POST", "/api/segments/spans/search", `{"direction":"asc","page":1,"perPage":100,"sort":"created_at"}`},
		{"POST", "/api/segments/spans/search", `{"direction":"asc","page":1,"perPage":100,"seed":7,"sort":"random"}`},
		{"POST", "/api/segments/spans/count", `{"kind":"tag"}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	n := len(*got)
	for i, err := range []error{
		func() error { _, err := c.GetSpan(ctx, 7, "", 0); return err }(),
		func() error { _, err := c.QueryVideoSpans(ctx, 7, 0, SpanQuery{Operator: SpanUnion}); return err }(),
		func() error {
			_, err := c.FindSpans(ctx, SpanSearch{Derived: &SpanQuery{}}, ListOptions{PerPage: 1})
			return err
		}(),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}
