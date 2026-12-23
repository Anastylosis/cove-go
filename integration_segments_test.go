//go:build integration || integration_rw

package cove

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func TestIntegrationSegments(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	video := rigVideos(t, c, 1)[0].ID
	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	add := func(s SegmentCreate) *Segment {
		t.Helper()
		out := must(c.CreateSegment(ctx, video, s))(t)
		t.Cleanup(func() { _ = c.DeleteSegment(context.Background(), video, out.ID) })
		return out
	}

	a := add(SegmentCreate{StartSec: 0, EndSec: ptr(1.0), Title: name, TagID: tag.ID, Kind: "tag"})
	b := add(SegmentCreate{StartSec: 2, EndSec: ptr(3.5), Title: name + " b", TagID: tag.ID, Kind: name, Payload: json.RawMessage(`{"n":1}`), Confidence: ptr(0.5), ColorHint: "red"})
	if a.SourceKey != "user" || *a.TagName != name || a.HostID != video || a.HostType != KindVideo {
		t.Errorf("created segment = %+v", a)
	}
	var he *HTTPError
	if _, err := c.CreateSegment(ctx, video, SegmentCreate{Kind: "tag"}); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("a tag segment without a tag = %v, want a 400", err)
	}
	u := must(c.UpdateSegment(ctx, video, b.ID, SegmentUpdate{EndSec: ptr(4.0)}))(t)
	if *u.EndSec != 4 || u.StartSec != 2 || *u.Title != name+" b" || *u.Confidence != 0.5 || *u.ColorHint != "red" || !json.Valid(u.Payload) || *u.TagID != tag.ID {
		t.Errorf("updated segment = %+v", u)
	}
	if cl := must(c.ClearSegmentFields(ctx, video, b.ID, SegmentFieldColorHint, SegmentFieldPayload))(t); cl.ColorHint != nil || (len(cl.Payload) > 0 && string(cl.Payload) != "null") || *cl.EndSec != 4 {
		t.Errorf("cleared segment = %+v", cl)
	}
	if ss := must(c.VideoSegments(ctx, video))(t); len(ss) < 2 {
		t.Errorf("VideoSegments = %+v", ss)
	}
	if got := must(c.GetSegment(ctx, b.ID))(t); got.ID != b.ID || got.HostID != video {
		t.Errorf("GetSegment = %+v", got)
	}
	f := SegmentFilter{TitleIncludes: name, SourceKey: "user", VideoIDs: []int{video}, TagIDs: []int{tag.ID}}
	if ss, total, err := c.FindSegments(ctx, f, ListOptions{PerPage: 10}); err != nil || total != 2 || ss[0].ID != a.ID {
		t.Errorf("FindSegments = %+v, %d, %v", ss, total, err)
	}
	if ss := must(c.FindAllSegments(ctx, SegmentFilter{Kind: name}))(t); len(ss) != 1 || ss[0].ID != b.ID {
		t.Errorf("segments by kind = %+v", ss)
	}
	if tot := must(c.SegmentTotals(ctx, f))(t); tot.Count != 2 || tot.DurationSec != 3 {
		t.Errorf("SegmentTotals = %+v", tot)
	}
	inUse := func(vs []ValueCount, v string) bool {
		return slices.ContainsFunc(vs, func(x ValueCount) bool { return x.Value == v && x.Count > 0 })
	}
	if ks := must(c.SegmentKinds(ctx))(t); !inUse(ks, name) {
		t.Errorf("SegmentKinds = %+v", ks)
	}
	if ks := must(c.SegmentSources(ctx))(t); !inUse(ks, "user") {
		t.Errorf("SegmentSources = %+v", ks)
	}

	noErr(t, c.SetSegmentImageFromFrame(ctx, b.ID, nil))
	if img, _, err := c.EntityImage(ctx, KindSegment, b.ID, 0); err != nil || len(img) == 0 {
		t.Errorf("segment image = %d bytes, %v", len(img), err)
	}
	noErr(t, c.SetEntityImage(ctx, KindSegment, b.ID, bytes.NewReader(tinyJPEG(t)), "image/jpeg"))
	noErr(t, c.DeleteEntityImage(ctx, KindSegment, b.ID))

	itSpans(t, c, video, tag.ID, a.ID)

	if n := must(c.RemoveTagFromSegments(ctx, tag.ID, []int{a.ID, b.ID}))(t); n != 2 {
		t.Errorf("RemoveSegmentTag = %d", n)
	}
	if _, err := c.GetSegment(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a tag segment without its tag = %v, want ErrNotFound", err)
	}
	if got := must(c.GetVideoSegment(ctx, video, b.ID))(t); got.TagID != nil {
		t.Errorf("tag left on the segment: %d", *got.TagID)
	}
	noErr(t, c.DeleteSegment(ctx, video, b.ID))
	if _, err := c.GetSegment(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted segment = %v", err)
	}
}

func itSpans(t *testing.T, c *Client, video, tagID, segmentID int) {
	t.Helper()
	ctx := context.Background()
	const raw = 1 // the built-in profile that shows every segment as it is
	if d := must(c.VideoSpans(ctx, video, 0))(t); d.ProfileID == 0 || len(d.Spans) != 0 {
		t.Errorf("default profile = %+v, want no span under its 10 seconds", d)
	}
	set := must(c.VideoSpans(ctx, video, raw))(t)
	i := slices.IndexFunc(set.Spans, func(s Span) bool { return slices.Contains(s.SegmentIDs, segmentID) })
	if i < 0 || set.ProfileID != raw {
		t.Fatalf("no span from segment %d: %+v", segmentID, set)
	}
	if d := must(c.GetSpan(ctx, video, set.Spans[i].Key, set.ProfileID))(t); d.VideoID != video || len(d.Intervals) == 0 {
		t.Errorf("GetSpan = %+v", d)
	}
	q := SpanQuery{Operator: SpanUnion, Operands: []SpanOperand{{TagIDs: []int{tagID}}}, MergeGapSec: ptr(0.0), MinDurationSec: ptr(0.0)}
	if ss := must(c.QueryVideoSpans(ctx, video, 0, q))(t); len(ss) != 2 || ss[1].EndSec != 4 {
		t.Errorf("QueryVideoSpans = %+v", ss)
	}
	s := SpanSearch{ProfileID: raw, TagIDs: []int{tagID}}
	if p := must(c.FindSpans(ctx, s, ListOptions{PerPage: 10, Sort: "start_sec"}))(t); len(p.Items) != 2 || p.Items[0].Span.StartSec != 0 || p.Items[0].VideoID != video {
		t.Errorf("FindSpans = %+v", p)
	}
	if n := must(c.CountSpans(ctx, s))(t); n.Count != 2 || n.DurationSec != 3 {
		t.Errorf("CountSpans = %+v", n)
	}
	if n := must(c.CountSpans(ctx, SpanSearch{Derived: &q}))(t); n.Count != 2 {
		t.Errorf("CountSpans of a query = %+v", n)
	}
}

func TestIntegrationSpanOrder(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	vs := rigVideos(t, c, 2)
	tag := must(c.CreateTag(ctx, TagCreate{Name: "cove-go-it-" + randHex(3)}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	for _, v := range vs {
		sg := must(c.CreateSegment(ctx, v.ID, SegmentCreate{EndSec: ptr(1.0), TagID: tag.ID, Kind: "tag"}))(t)
		t.Cleanup(func() { _ = c.DeleteSegment(context.Background(), v.ID, sg.ID) })
	}
	stored := SpanSearch{ProfileID: 1, TagIDs: []int{tag.ID}}
	derived := SpanSearch{Derived: &SpanQuery{Operator: SpanUnion, Operands: []SpanOperand{{TagIDs: []int{tag.ID}}}, MinDurationSec: ptr(0.0)}}
	order := func(s SpanSearch, o ListOptions) []int {
		t.Helper()
		var ids []int
		for _, it := range must(c.FindSpans(ctx, s, o))(t).Items {
			ids = append(ids, it.VideoID)
		}
		return ids
	}
	want := []int{vs[0].ID, vs[1].ID}
	for _, organized := range []bool{!vs[0].Organized, vs[0].Organized} {
		must(c.UpdateVideo(ctx, vs[0].ID, VideoUpdate{Organized: ptr(organized)}))(t)
		for name, s := range map[string]SpanSearch{"stored": stored, "derived": derived} {
			// One scan can create both at once, and derived spans have no order then.
			tie := name == "derived" && vs[0].CreatedAt.Equal(vs[1].CreatedAt)
			if got := order(s, ListOptions{}); !tie && !slices.Equal(got, want) {
				t.Errorf("%s spans after an edit = %v, want %v", name, got, want)
			}
			if got := order(s, ListOptions{Sort: "updated_at"}); !slices.Equal(got, []int{want[1], want[0]}) {
				t.Errorf("%s spans by update = %v", name, got)
			}
			shuffles := map[int]bool{}
			for seed := 1; seed <= 20; seed++ {
				a := order(s, ListOptions{Sort: "random", Seed: seed})
				if !slices.Equal(a, order(s, ListOptions{Sort: "random", Seed: seed})) {
					t.Errorf("%s spans: seed %d gave two orders", name, seed)
				}
				shuffles[a[0]] = true
			}
			if len(shuffles) != 2 {
				t.Errorf("%s spans: the seed changes nothing", name)
			}
		}
	}
}
