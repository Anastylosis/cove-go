//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestIntegrationDetections(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	src := "cove-go-it-" + randHex(3)
	video := rigVideos(t, c, 1)[0].ID
	image := s.image(ctx, src).ID
	for _, h := range []struct {
		kind Kind
		id   int
	}{{KindVideo, video}, {KindImage, image}} {
		in := DetectionDefinition{FrameWidth: 100, FrameHeight: 50, Class: "face", Score: 0.5, X: 0.25, Y: 0.25, W: 0.5, H: 0.5,
			Extra: []byte(`{"a":1}`), RefKind: "cove-go-it", RefID: 1 << 40, GroupKey: "g", SourceKey: src, SourceRunID: "run"}
		if h.kind == KindVideo {
			in.ObservedAtSec = ptr(1.5)
		}
		d := must(c.CreateDetection(ctx, h.kind, h.id, in))(t)
		if d.HostType != h.kind || d.HostID != h.id || *d.RefID != 1<<40 || d.X != 0.25 || d.CreatedAt.IsZero() {
			t.Errorf("CreateDetection = %+v", d)
		}
		up := d.Definition()
		up.Class, up.GroupKey, up.Extra = "cat", "", nil
		if u := must(c.UpdateDetection(ctx, h.kind, h.id, d.ID, up))(t); u.Class != "cat" || u.GroupKey != nil || *u.SourceRunID != "run" {
			t.Errorf("UpdateDetection = %+v", u)
		}
		if g := must(c.GetDetection(ctx, h.kind, h.id, d.ID))(t); g.Class != "cat" {
			t.Errorf("GetDetection = %+v", g)
		}
		if ds := must(c.Detections(ctx, h.kind, h.id))(t); len(ds) == 0 {
			t.Error("no detections")
		}
		noErr(t, c.DeleteDetection(ctx, h.kind, h.id, d.ID))
		if _, err := c.GetDetection(ctx, h.kind, h.id, d.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("a deleted detection = %v, want ErrNotFound", err)
		}
	}
}

func TestIntegrationAIData(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	src := "cove-go-it-" + randHex(3)
	video := rigVideos(t, c, 1)[0].ID
	det := DetectionDefinition{ObservedAtSec: ptr(1.0), FrameWidth: 1, FrameHeight: 1, Class: "cat", W: 1, H: 1, SourceKey: src}
	_ = must(c.CreateDetection(ctx, KindVideo, video, det))(t)
	seg := must(c.CreateSegment(ctx, video, SegmentCreate{StartSec: 1, Kind: "cat", SourceKey: src}))(t)
	t.Cleanup(func() { _ = c.DeleteSegment(context.Background(), video, seg.ID) })
	mine := AIDataScope{SourceKey: src}

	s := must(c.AIDataSummary(ctx, mine))(t)
	if s.TotalCount != 2 || s.Totals[AIDetections] != 1 || s.Totals[AISegments] != 1 {
		t.Errorf("AIDataSummary = %+v", s)
	}
	if n := must(c.PurgeAIData(ctx, AIDataPurge{AIDataScope: mine, DryRun: true}))(t); n[AIDetections] != 1 || n[AISegments] != 1 {
		t.Errorf("a dry run = %v", n)
	}
	only := mine
	only.Kinds, only.HostType, only.HostID = []AIDataKind{AIDetections}, KindVideo, video
	if n := must(c.PurgeAIData(ctx, AIDataPurge{AIDataScope: only}))(t); n[AIDetections] != 1 || n[AISegments] != 0 {
		t.Errorf("purging detections = %v", n)
	}
	mine.Kinds = []AIDataKind{AISegments}
	if n := must(c.PurgeAIData(ctx, AIDataPurge{AIDataScope: mine}))(t); n[AISegments] != 1 {
		t.Errorf("purging the rest = %v", n)
	}
	if s := must(c.AIDataSummary(ctx, mine))(t); s.TotalCount != 0 {
		t.Errorf("after the purge = %+v", s)
	}
	mine.Kinds = nil
	if n := must(c.DeleteEmbeddings(ctx, mine))(t); n != 0 {
		t.Errorf("DeleteEmbeddings = %d", n)
	}
}

// The rig has no extension that makes these, so the lists are empty.
func TestIntegrationAIReads(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	video := rigVideos(t, c, 1)[0].ID
	if _, _, err := c.FindAIRuns(ctx, AIRunFilter{TargetType: KindVideo, TargetID: video, Status: AIRunCompleted}, ListOptions{PerPage: 10}); err != nil {
		t.Error(err)
	}
	_ = must(c.AIRunFacets(ctx, KindVideo, ""))(t)
	if _, err := c.GetAIRun(ctx, 1<<30); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetAIRun = %v, want ErrNotFound", err)
	}
	if _, _, err := c.FindEmbeddings(ctx, EmbeddingFilter{HostType: KindVideo, HostID: video}, ListOptions{PerPage: 10}); err != nil {
		t.Error(err)
	}
	if _, err := c.GetEmbedding(ctx, 1<<30); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetEmbedding = %v, want ErrNotFound", err)
	}
	_ = must(c.SearchEmbeddings(ctx, EmbeddingSearch{Vector: []float32{1, 0, 0}, HostType: KindVideo}))(t)
	if _, err := c.SearchEmbeddings(ctx, EmbeddingSearch{Text: "x", KindFamily: "none"}); !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "encoder") {
		t.Errorf("a text no extension reads = %v, want ErrConflict", err)
	}
	if s, err := c.VideoShots(ctx, video, 0); s != nil || err != nil {
		t.Errorf("VideoShots = %+v, %v, want nil", s, err)
	}
	if ss := must(c.VideoShotSets(ctx, video))(t); len(ss) != 0 {
		t.Errorf("VideoShotSets = %+v", ss)
	}
	if err := c.DeleteVideoShots(ctx, video, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteVideoShots = %v, want ErrNotFound", err)
	}
}
