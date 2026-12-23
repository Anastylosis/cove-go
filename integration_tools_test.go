//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestIntegrationCutAndConvert(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	host, box := s.dir("cut")
	s.clip(host, "cut.mp4")
	s.clip(host, "convert.mp4")
	s.scan(ctx, box)
	cut, conv := s.video(ctx, box+"/cut.mp4"), s.video(ctx, box+"/convert.mp4")
	dur := cut.Files[0].Duration
	if dur < 2 {
		t.Fatalf("clip lasts %v s", dur)
	}

	p := must(c.PreviewCut(ctx, cut.ID, true, TimeRange{dur / 4, dur / 2}))(t)
	if p.FileID != *cut.PrimaryFileID || !p.Exact || len(p.Kept) != 2 || p.RemovedSeconds <= 0 || p.OutputDuration >= dur {
		t.Errorf("cut preview = %+v", p)
	}
	var he *HTTPError
	if _, err := c.PreviewCut(ctx, cut.ID, false, TimeRange{dur + 5, dur + 6}); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("a cut past the end = %v", err)
	}
	if _, err := c.PreviewCut(ctx, 1<<30, false, TimeRange{0, 1}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a cut of a missing video = %v", err)
	}
	st := must(c.CutVideos(ctx, []VideoCut{{VideoID: cut.ID, FileID: p.FileID, Remove: []TimeRange{{dur / 4, dur / 2}}}}, EncodeOptions{}))(t)
	if st.ItemCount != 1 {
		t.Errorf("cut start = %+v", st)
	}
	wait(t, c, st.JobID)
	if v := must(c.GetVideo(ctx, cut.ID))(t); len(v.Files) != 2 {
		t.Errorf("after a cut without replacing, the video has %d files, want the original and the cut", len(v.Files))
	}

	if es := must(c.Encoders(ctx))(t); len(es) == 0 {
		t.Error("no encoders")
	}
	cs := must(c.ConvertVideos(ctx, []int{conv.ID}, ConversionOptions{EncodeOptions: EncodeOptions{Codec: "copy", Container: "mkv"},
		ConvertMarginalSavings: true, ConvertEvenIfLarger: true}))(t)
	wait(t, c, cs.JobID)
	if v := must(c.GetVideo(ctx, conv.ID))(t); len(v.Files) != 2 {
		t.Errorf("after a conversion the video has %d files, want 2", len(v.Files))
	}
}

func TestIntegrationPrimaryFileAlignment(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	host, box := s.dir("align")
	s.clip(host, "a.mp4")
	s.clip(host, "b.mp4")
	s.scan(ctx, box)
	a, b := s.video(ctx, box+"/a.mp4"), s.video(ctx, box+"/b.mp4")
	v := must(c.MergeVideos(ctx, a.ID, []int{b.ID}, MergeOptions{}))(t)
	if len(v.Files) != 2 {
		t.Fatalf("merged video has %d files", len(v.Files))
	}
	primary := *v.PrimaryFileID
	other := v.Files[0].ID
	if other == primary {
		other = v.Files[1].ID
	}

	f := must(c.VideoAlignmentFiles(ctx, v.ID))(t)
	if *f.PrimaryFileID != primary || len(f.Files) != 2 || !f.Files[0].Available {
		t.Errorf("alignment files = %+v", f)
	}
	as := must(c.AssessPrimaryFile(ctx, v.ID, other))(t)
	if *as.SourceFileID != primary || as.TargetFileID != other || !as.Equivalent || !as.CanAlign || as.DependencyCount != 0 {
		t.Errorf("assessment = %+v", as)
	}
	pr := must(c.FindAlignment(ctx, v.ID, primary, other))(t)
	if pr.Message == "" {
		t.Errorf("proposal = %+v", pr)
	}
	d := f.Files[0].Duration
	pv := must(c.PreviewAlignment(ctx, v.ID, AlignmentReview{SourceFileID: primary, TargetFileID: other, SourceDuration: d, TargetDuration: d,
		Anchors: []AlignmentAnchor{{0, 0, 0}, {d / 2, d / 2, 0}}}))(t)
	if len(pv.Items) != 0 || pv.Message == "" {
		t.Errorf("preview = %+v", pv)
	}
	if _, err := c.ChangePrimaryFile(ctx, v.ID, PrimaryFileChange{FileID: other, ExpectedPrimaryFileID: other, Resolution: "direct"}); !errors.Is(err, ErrConflict) {
		t.Errorf("a stale expected primary = %v", err)
	}
	if ch, err := c.ChangePrimaryFile(ctx, v.ID, PrimaryFileChange{FileID: other, ExpectedPrimaryFileID: primary, Resolution: "direct"}); err != nil || ch.Mapped != 0 || ch.Deleted != 0 {
		t.Errorf("change primary = %+v, %v", ch, err)
	}
	if got := must(c.GetVideo(ctx, v.ID))(t); *got.PrimaryFileID != other {
		t.Errorf("primary = %d, want %d", *got.PrimaryFileID, other)
	}
}

func wait(t *testing.T, c *Client, job string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, err := c.WaitJob(ctx, job, pollEvery); err != nil {
		t.Fatal(err)
	}
}
