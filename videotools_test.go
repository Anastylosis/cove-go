package cove

import (
	"context"
	"testing"
)

func TestCutAndConversionRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"fileId":9,"sourceDuration":10,"exact":false,"kept":[{"start":0,"end":2},{"start":4,"end":10}],"outputDuration":8,"removedSeconds":2,"sourceBytes":1000,"estimatedBytes":800,"items":[{"kind":"segment","id":1,"title":null,"start":3,"end":null,"outcome":"removed","newStart":null,"newEnd":null}],"jobId":"j-2","itemCount":1}`)
	p := must(c.PreviewCut(ctx, 5, false, TimeRange{2, 4}))(t)
	if p.FileID != 9 || len(p.Kept) != 2 || p.Items[0].Outcome != "removed" || p.EstimatedBytes != 800 {
		t.Errorf("PreviewCut = %+v", p)
	}
	_ = must(c.PreviewCut(ctx, 5, true, TimeRange{0, 1}, TimeRange{3, 4}))(t)
	s := must(c.CutVideos(ctx, []VideoCut{{VideoID: 5, FileID: 9, Remove: []TimeRange{{2, 4}}}}, EncodeOptions{}))(t)
	if s.JobID != "j-2" || s.ItemCount != 1 {
		t.Errorf("CutVideos = %+v", s)
	}
	_ = must(c.CutVideos(ctx, []VideoCut{{VideoID: 5, FileID: 9, Remove: []TimeRange{{2, 4}}}}, EncodeOptions{Codec: "h264", Container: "mkv", Effort: "balancedSoftware", OutputFrameRate: 24, ReplaceOriginal: true}))(t)
	_ = must(c.ConvertVideos(ctx, []int{5, 6}, ConversionOptions{}))(t)
	_ = must(c.ConvertVideos(ctx, []int{5}, ConversionOptions{EncodeOptions: EncodeOptions{Codec: "copy", Container: "mkv"}, ConvertMarginalSavings: true, ConvertEvenIfLarger: true}))(t)
	for i, w := range []struct{ method, path, body string }{
		{"POST", "/api/videos/5/cut/preview", `{"exact":false,"remove":[{"start":2,"end":4}]}`},
		{"POST", "/api/videos/5/cut/preview", `{"exact":true,"remove":[{"start":0,"end":1},{"start":3,"end":4}]}`},
		{"POST", "/api/videos/cut", `{"videos":[{"videoId":5,"fileId":9,"remove":[{"start":2,"end":4}]}]}`},
		{"POST", "/api/videos/cut", `{"codec":"h264","container":"mkv","effort":"balancedSoftware","outputFrameRate":24,"replaceOriginal":true,"videos":[{"videoId":5,"fileId":9,"remove":[{"start":2,"end":4}]}]}`},
		{"POST", "/api/video-conversion", `{"videoIds":[5,6]}`},
		{"POST", "/api/video-conversion", `{"codec":"copy","container":"mkv","convertEvenIfLarger":true,"convertMarginalSavings":true,"videoIds":[5]}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	e, gotE := replier(t, 200, `[{"codec":"hevc","encoder":"libx265","hardware":false},{"codec":"av1","encoder":null,"hardware":false}]`)
	if es := must(e.Encoders(ctx))(t); len(es) != 2 || *es[0].Encoder != "libx265" || es[1].Encoder != nil {
		t.Errorf("Encoders = %+v", es)
	}
	wantReq(t, *gotE, 0, "GET", "/api/video-conversion/encoders", "")

	n := len(*got)
	for _, err := range []error{
		func() error { _, err := c.PreviewCut(ctx, 5, false); return err }(),
		func() error { _, err := c.CutVideos(ctx, nil, EncodeOptions{}); return err }(),
		func() error { _, err := c.ConvertVideos(ctx, nil, ConversionOptions{}); return err }(),
		func() error {
			_, err := c.ConvertVideos(ctx, []int{1}, ConversionOptions{EncodeOptions: EncodeOptions{OutputFrameRate: 500}})
			return err
		}(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestAlignmentRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"primaryFileId":9,"files":[{"id":9,"basename":"a.mp4","duration":10,"available":true}],"sourceFileId":9,"targetFileId":10,"sourceDuration":10,"targetDuration":10.5,"equivalent":false,"match":"misaligned","canAlign":true,"dependencyCounts":{"segment":2},"dependencyCount":2,"anchors":[{"sourceSec":1,"targetSec":1.5,"section":0}],"sampleStep":0.5,"message":"m","dependencies":[{"kind":"segment","id":1,"title":null,"startSec":2,"endSec":3,"mapped":{"startSec":2.5,"endSec":3.5}},{"kind":"clip","id":2,"title":"c","startSec":8,"endSec":null,"mapped":null}],"comparisons":[{"kind":"segment","id":1,"title":null,"sourceSec":2.5,"targetSec":3,"sourceThumbnail":"data:image/jpeg;base64,AA==","targetThumbnail":null}],"comparisonCounts":{"segment":1,"clip":1},"mapped":2,"deleted":1}`)
	f := must(c.VideoAlignmentFiles(ctx, 5))(t)
	if *f.PrimaryFileID != 9 || !f.Files[0].Available {
		t.Errorf("VideoAlignmentFiles = %+v", f)
	}
	a := must(c.AssessPrimaryFile(ctx, 5, 10))(t)
	if a.Match != "misaligned" || !a.CanAlign || a.DependencyCounts["segment"] != 2 || *a.SourceFileID != 9 {
		t.Errorf("AssessPrimaryFile = %+v", a)
	}
	pr := must(c.FindAlignment(ctx, 5, 9, 10))(t)
	if len(pr.Anchors) != 1 || pr.Anchors[0].TargetSec != 1.5 {
		t.Errorf("FindAlignment = %+v", pr)
	}
	pv := must(c.PreviewAlignment(ctx, 5, AlignmentReview{SourceFileID: 9, TargetFileID: 10, SourceDuration: 10, TargetDuration: 10.5, Anchors: pr.Anchors}))(t)
	if len(pv.Items) != 2 || pv.Items[0].Mapped.EndSec != 3.5 || pv.Items[1].Mapped != nil || pv.Comparisons[0].TargetThumbnail != nil {
		t.Errorf("PreviewAlignment = %+v", pv)
	}
	ch, err := c.ChangePrimaryFile(ctx, 5, PrimaryFileChange{FileID: 10, ExpectedPrimaryFileID: 9, Resolution: "align", Anchors: pr.Anchors, Delete: []TimedRef{{"clip", 2}}})
	if err != nil || ch.Mapped != 2 || ch.Deleted != 1 {
		t.Errorf("ChangePrimaryFile = %+v, %v", ch, err)
	}
	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/videos/5/alignments", ""},
		{"POST", "/api/videos/5/alignments/assess", `{"sourceFileId":0,"targetFileId":10}`},
		{"POST", "/api/videos/5/alignments/analyze", `{"sourceFileId":9,"targetFileId":10}`},
		{"POST", "/api/videos/5/alignments/preview", `{"sourceFileId":9,"targetFileId":10,"sourceDuration":10,"targetDuration":10.5,"anchors":[{"sourceSec":1,"targetSec":1.5,"section":0}]}`},
		{"POST", "/api/videos/5/alignments/apply", `{"fileId":10,"expectedPrimaryFileId":9,"resolution":"align","anchors":[{"sourceSec":1,"targetSec":1.5,"section":0}],"deleteDependencies":[{"kind":"clip","id":2}]}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	n := len(*got)
	for _, err := range []error{
		func() error { _, err := c.PreviewAlignment(ctx, 5, AlignmentReview{}); return err }(),
		func() error {
			_, err := c.ChangePrimaryFile(ctx, 5, PrimaryFileChange{FileID: 10, Resolution: "direct"})
			return err
		}(),
		func() error {
			_, err := c.ChangePrimaryFile(ctx, 5, PrimaryFileChange{FileID: 10, ExpectedPrimaryFileID: 9, Resolution: "move"})
			return err
		}(),
		func() error {
			_, err := c.ChangePrimaryFile(ctx, 5, PrimaryFileChange{FileID: 10, ExpectedPrimaryFileID: 9, Resolution: "align"})
			return err
		}(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}
