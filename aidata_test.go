package cove

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestDetectionRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":3,"hostType":"image","hostId":7,"class":"face","score":0.5,"x":0.1,"y":0.2,"w":0.3,"h":0.4,"frameWidth":10,"frameHeight":20,"refKind":"face","refId":9,"sourceKey":"s","extra":{"a":1}}`)
	d := must(c.GetDetection(ctx, KindImage, 7, 3))(t)
	if d.HostType != KindImage || *d.RefID != 9 || d.X != 0.1 {
		t.Errorf("GetDetection = %+v", d)
	}
	_ = must(c.UpdateDetection(ctx, KindImage, 7, 3, d.Definition()))(t)
	_ = must(c.CreateDetection(ctx, KindVideo, 8, DetectionDefinition{ObservedAtSec: ptr(0.0), FrameWidth: 1, FrameHeight: 1, Class: "cat", W: 1, H: 1}))(t)
	noErr(t, c.DeleteDetection(ctx, KindVideo, 8, 3))
	_ = must(c.GetDetection(ctx, KindVideo, 8, 3))(t)
	_ = must(c.UpdateDetection(ctx, KindVideo, 8, 3, DetectionDefinition{Class: "cat"}))(t)
	_ = must(c.CreateDetection(ctx, KindImage, 7, DetectionDefinition{Class: "cat"}))(t)
	noErr(t, c.DeleteDetection(ctx, KindImage, 7, 3))
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/images/7/detections/3", ""},
		{"PUT", "/api/images/7/detections/3", `{"frameWidth":10,"frameHeight":20,"class":"face","score":0.5,"x":0.1,"y":0.2,"w":0.3,"h":0.4,"extra":{"a":1},"refKind":"face","refId":9,"sourceKey":"s"}`},
		{"POST", "/api/videos/8/detections", `{"observedAtSec":0,"frameWidth":1,"frameHeight":1,"class":"cat","score":0,"x":0,"y":0,"w":1,"h":1}`},
		{"DELETE", "/api/videos/8/detections/3", ""},
		{"GET", "/api/videos/8/detections/3", ""},
		{"PUT", "/api/videos/8/detections/3", `{"frameWidth":0,"frameHeight":0,"class":"cat","score":0,"x":0,"y":0,"w":0,"h":0,"sourceKey":"user"}`},
		{"POST", "/api/images/7/detections", `{"frameWidth":0,"frameHeight":0,"class":"cat","score":0,"x":0,"y":0,"w":0,"h":0}`},
		{"DELETE", "/api/images/7/detections/3", ""},
	})
	l, gotL := replier(t, 200, `[{"id":3,"shotCount":2}]`)
	if ds := must(l.Detections(ctx, KindVideo, 8))(t); ds[0].ID != 3 {
		t.Errorf("Detections = %+v", ds)
	}
	if ss := must(l.VideoShotSets(ctx, 8))(t); ss[0].ShotCount != 2 {
		t.Errorf("VideoShotSets = %+v", ss)
	}
	_ = must(l.Detections(ctx, KindImage, 7))(t)
	wantReqs(t, *gotL, []reqCase{{"GET", "/api/videos/8/detections", ""}, {"GET", "/api/videos/8/shots/sets", ""}, {"GET", "/api/images/7/detections", ""}})
}

func TestShotRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":1,"fps":25,"shots":[{"startSec":0,"endSec":2.5,"endFrame":62}]}`)
	if s := must(c.VideoShots(ctx, 8, 0))(t); *s.FPS != 25 || s.Shots[0].EndSec != 2.5 || *s.Shots[0].EndFrame != 62 {
		t.Errorf("VideoShots = %+v", s)
	}
	noErr(t, c.DeleteVideoShots(ctx, 8, 4))
	wantReqs(t, *got, []reqCase{{"GET", "/api/videos/8/shots", ""}, {"DELETE", "/api/videos/8/shots?fileId=4", ""}})
	n, _ := replier(t, 204, "")
	if s, err := n.VideoShots(ctx, 8, 0); s != nil || err != nil {
		t.Errorf("a video without shots = %+v, %v, want nil", s, err)
	}
}

func TestAIRunRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":1,"status":"completed","targetType":"video","models":[{"name":"m"}],"items":[{"id":1,"runKey":"r"}],"totalCount":4}`)
	rs, n, err := c.FindAIRuns(ctx, AIRunFilter{TargetType: KindVideo, TargetID: 5, SourceKey: "s", RunKey: "r", Status: AIRunFailed}, ListOptions{Page: 2, PerPage: 10})
	if err != nil || n != 4 || rs[0].RunKey != "r" {
		t.Errorf("FindAIRuns = %+v, %d, %v", rs, n, err)
	}
	_, _, _ = c.FindAIRuns(ctx, AIRunFilter{}, ListOptions{})
	if r := must(c.GetAIRun(ctx, 1))(t); r.Status != AIRunCompleted || r.TargetType != KindVideo {
		t.Errorf("GetAIRun = %+v", r)
	}
	f, gotF := replier(t, 200, `{"sources":[{"sourceKey":"s","runCount":3}],"models":[{"key":"m","name":null}]}`)
	if x := must(f.AIRunFacets(ctx, KindFace, "s"))(t); x.Sources[0].RunCount != 3 || x.Models[0].Key != "m" {
		t.Errorf("AIRunFacets = %+v", x)
	}
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/ai-runs?page=2&perPage=10&runKey=r&sourceKey=s&status=failed&targetId=5&targetType=video", ""},
		{"GET", "/api/ai-runs?page=1&perPage=250", ""},
		{"GET", "/api/ai-runs/1", ""},
	})
	wantReqs(t, *gotF, []reqCase{{"GET", "/api/ai-runs/facets?include=models&sourceKey=s&targetType=face", ""}})
}

func TestEmbeddingRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":1,"hostType":"face","hostId":2,"modality":"face","dim":2,"vector":[0.5,-1],"items":[{"id":1}],"totalCount":4,"removedCounts":{"embedding":6}}`)
	if _, n, err := c.FindEmbeddings(ctx, EmbeddingFilter{HostType: KindFace, HostID: 2, Kind: "k", KindFamily: "f", SourceKey: "s", SourceRunID: "r"}, ListOptions{PerPage: 5}); err != nil || n != 4 {
		t.Errorf("FindEmbeddings = %d, %v", n, err)
	}
	if e := must(c.GetEmbedding(ctx, 1))(t); e.HostType != KindFace || e.Vector[1] != -1 || e.Modality != ModalityFace {
		t.Errorf("GetEmbedding = %+v", e)
	}
	if n := must(c.DeleteEmbeddings(ctx, AIDataScope{SourceKey: "s", Modality: ModalityFace}))(t); n != 6 {
		t.Errorf("DeleteEmbeddings = %d", n)
	}
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/embeddings?hostId=2&hostType=face&kind=k&kindFamily=f&page=1&perPage=5&sourceKey=s&sourceRunId=r", ""},
		{"GET", "/api/embeddings/1", ""},
		{"DELETE", "/api/embeddings", `{"sourceKey":"s","modality":"face"}`},
	})
	s, gotS := replier(t, 200, `[{"embeddingId":4,"hostType":"image","hostId":3,"distance":0.25}]`)
	if m := must(s.SearchEmbeddings(ctx, EmbeddingSearch{Vector: []float32{1, 0}, Limit: 3}))(t); m[0].EmbeddingID != 4 || m[0].HostID != 3 || m[0].Distance != 0.25 {
		t.Errorf("SearchEmbeddings = %+v", m)
	}
	_ = must(s.SearchEmbeddings(ctx, EmbeddingSearch{Text: "a cat", KindFamily: "clip", IsSemantic: ptr(false)}))(t)
	wantReqs(t, *gotS, []reqCase{
		{"POST", "/api/embeddings/search", `{"queryVector":[1,0],"k":3}`},
		{"POST", "/api/embeddings/search", `{"queryText":"a cat","kindFamily":"clip","isSemantic":false}`},
	})
}

func TestAIDataRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"items":[{"kind":"segment","sourceKey":"user","hostType":"video","count":2}],"totals":{"segment":2},"totalCount":2,"removedCounts":{"segment":2,"aiRun":1}}`)
	if s := must(c.AIDataSummary(ctx, AIDataScope{SourceKey: "s", HostType: KindVideo, HostID: 5, Kinds: []AIDataKind{AISegments, AIFaces}}))(t); s.Totals[AISegments] != 2 || s.Items[0].HostType != KindVideo {
		t.Errorf("AIDataSummary = %+v", s)
	}
	_ = must(c.AIDataSummary(ctx, AIDataScope{}))(t)
	if n := must(c.PurgeAIData(ctx, AIDataPurge{AIDataScope: AIDataScope{SourceKey: "s", Kinds: []AIDataKind{AIShotSets}}}))(t); n[AIRuns] != 1 {
		t.Errorf("PurgeAIData = %v", n)
	}
	_ = must(c.PurgeAIData(ctx, AIDataPurge{DryRun: true}))(t)
	_ = must(c.PurgeAIData(ctx, AIDataPurge{WholeLibrary: true}))(t)
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/ai-data/summary?hostId=5&hostType=video&kinds=segment%2Cface&sourceKey=s", ""},
		{"GET", "/api/ai-data/summary", ""},
		{"POST", "/api/ai-data/purge", `{"sourceKey":"s","kinds":["shotSet"],"dryRun":false}`},
		{"POST", "/api/ai-data/purge", `{"dryRun":true}`},
		{"POST", "/api/ai-data/purge", `{"dryRun":false}`},
	})
}

// Cove deletes every source's runs for an extension that has none.
func TestPurgeLooksForRuns(t *testing.T) {
	ctx := context.Background()
	p := AIDataPurge{AIDataScope: AIDataScope{SourceKey: "ext:a", Kinds: []AIDataKind{AIEmbeddings}}}
	look := reqCase{"GET", "/api/ai-runs?page=1&perPage=1&sourceKey=ext%3Aa", ""}
	none, got := replier(t, 200, `{"items":[],"totalCount":0}`)
	if _, err := none.PurgeAIData(ctx, p); err == nil {
		t.Error("a purge of a source without runs was sent")
	}
	wantReqs(t, *got, []reqCase{look})
	some, got := replier(t, 200, `{"items":[],"totalCount":2}`)
	_ = must(some.PurgeAIData(ctx, p))(t)
	wantReqs(t, *got, []reqCase{look, {"POST", "/api/ai-data/purge", `{"sourceKey":"ext:a","kinds":["embedding"],"dryRun":false}`}})
	run, got := replier(t, 200, `{}`)
	p.SourceRunID = "r"
	_ = must(run.PurgeAIData(ctx, p))(t)
	wantReqs(t, *got, []reqCase{{"POST", "/api/ai-data/purge", `{"sourceKey":"ext:a","sourceRunId":"r","kinds":["embedding"],"dryRun":false}`}})
}

func TestAIRefusals(t *testing.T) {
	ctx := context.Background()
	c := serve(t, func(http.ResponseWriter, *http.Request) { t.Error("a refused call sent a request") })
	second := func(_ any, err error) error { return err }
	purge := func(s AIDataScope) error { return second(c.PurgeAIData(ctx, AIDataPurge{AIDataScope: s})) }
	for i, err := range []error{
		purge(AIDataScope{}),
		purge(AIDataScope{Kinds: []AIDataKind{AISegments}}),
		purge(AIDataScope{HostType: KindVideo}),
		purge(AIDataScope{HostID: 5, Kinds: []AIDataKind{AISegments}}),
		purge(AIDataScope{SourceKey: "s"}),
		purge(AIDataScope{SourceKey: "s", HostType: KindVideo, Kinds: []AIDataKind{AISegments}}),
		purge(AIDataScope{HostType: KindVideo, HostID: -1, Kinds: []AIDataKind{AISegments}}),
		second(c.DeleteEmbeddings(ctx, AIDataScope{SourceKey: "s", HostType: KindVideo})),
		purge(AIDataScope{SourceKey: " ", HostType: KindVideo, HostID: 1, Kinds: []AIDataKind{AISegments}}),
		purge(AIDataScope{SourceKey: "s", Kinds: []AIDataKind{AIRuns}}),
		second(c.AIDataSummary(ctx, AIDataScope{HostID: 5})),
		second(c.DeleteEmbeddings(ctx, AIDataScope{})),
		second(c.DeleteEmbeddings(ctx, AIDataScope{SourceKey: "s", Kinds: []AIDataKind{AIFaces}})),
		second(c.SearchEmbeddings(ctx, EmbeddingSearch{})),
		second(c.SearchEmbeddings(ctx, EmbeddingSearch{Text: "x"})),
		second(c.AIRunFacets(ctx, KindTag, "")),
		second(c.Detections(ctx, KindAudio, 1)),
		second(c.CreateDetection(ctx, KindVideo, 1, DetectionDefinition{Extra: json.RawMessage(`{}`)})),
		c.DeleteDetection(ctx, KindTag, 1, 1),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
}
