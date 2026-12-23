//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestIntegrationFileHealth(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	im := s.image(ctx, "gone.jpg")
	other := s.image(ctx, "also-gone.jpg")
	picture := must(os.ReadFile(filepath.Join(s.host, "gone.jpg")))(t)
	for _, n := range []string{"gone.jpg", "also-gone.jpg"} {
		noErr(t, os.Remove(filepath.Join(s.host, n)))
	}

	st, err := c.StartFileHealth(ctx, FileHealthOptions{CheckIDs: []string{"missing-files"}, Paths: []string{s.box}})
	noErr(t, err)
	run := st.RunID
	waitJob(t, c, st.JobID, nil)
	t.Cleanup(func() { _ = c.DeleteFileHealthRun(context.Background(), run) })
	r := must(c.GetFileHealthRun(ctx, run))(t)
	if r.Status != "completed" || len(r.Checks) != 1 || r.CompletedAt == nil {
		t.Errorf("run = %+v", r)
	}
	if rs := must(c.FileHealthRuns(ctx, 5))(t); !slices.ContainsFunc(rs, func(x FileHealthRun) bool { return x.ID == run }) {
		t.Errorf("runs = %+v", rs)
	}
	issue := func(imageID int) FileHealthIssue {
		t.Helper()
		is := must(c.EntityFileHealth(ctx, KindImage, imageID))(t)
		if len(is) == 0 {
			t.Fatalf("no issue on image %d whose file is gone", imageID)
		}
		return is[0]
	}
	is := issue(im.ID)
	if is.CheckID != "missing-files" || is.Status != IssueOpen || is.EntityID != im.ID || !slices.Contains(is.Fixes, FixRemoveRecord) {
		t.Errorf("issue = %+v", is)
	}
	if sum := must(c.FileHealthSummary(ctx))(t); sum.Open < 2 || len(sum.Checks) == 0 || sum.LastRun == nil {
		t.Errorf("summary = %+v", sum)
	}

	noErr(t, c.IgnoreFileHealthIssue(ctx, is.ID))
	got, total, err := c.FileHealthIssues(ctx, FileHealthFilter{Status: IssueIgnored, EntityKind: "image", EntityID: im.ID}, ListOptions{PerPage: 10})
	if err != nil || total != 1 || got[0].ID != is.ID || got[0].IgnoredAt == nil {
		t.Errorf("ignored issues = %+v, %d, %v", got, total, err)
	}
	noErr(t, c.RestoreFileHealthIssue(ctx, is.ID))
	if err := c.RestoreFileHealthIssue(ctx, is.ID); !errors.Is(err, ErrConflict) {
		t.Errorf("restoring an open issue = %v, want ErrConflict", err)
	}
	if d := must(c.DiagnoseFileHealthIssue(ctx, is.ID, false))(t); d.Markdown == "" || d.Report["coveVersion"] == nil {
		t.Errorf("diagnostics = %+v", d)
	}

	// Another picture is refused, which only the issue tells.
	x := must(c.RelinkFileHealthIssue(ctx, is.ID, s.file("other.jpg", noiseJPEG(t))))(t)
	if f := issue(im.ID).LastFix; x.Applied != 0 || f == nil || f.Status != "failed" || f.Error == nil {
		t.Errorf("relink to another picture = %+v, last fix %+v", x, f)
	}
	moved := s.file("moved.jpg", picture)
	if x := must(c.RelinkFileHealthIssue(ctx, is.ID, moved))(t); x.Applied != 1 {
		t.Errorf("relink = %+v", x)
	}
	if got := must(c.GetImage(ctx, im.ID))(t); got.Files[0].Path != moved {
		t.Errorf("relinked image at %q, want %q", got.Files[0].Path, moved)
	}
	if x := must(c.FixFileHealthIssues(ctx, FixRemoveRecord, issue(other.ID).ID))(t); x.Applied+x.Queued != 1 {
		t.Errorf("remove record = %+v", x)
	} else if x.JobID != nil {
		waitJob(t, c, *x.JobID, nil)
	}
	if im2, err := c.GetImage(ctx, other.ID); err == nil && len(im2.Files) > 0 {
		t.Errorf("the removed record's file is still there: %+v", im2)
	}
	if x := must(c.FixAllFileHealthIssues(ctx, FixIgnore, FileHealthFilter{EntityKind: "image", EntityID: im.ID}))(t); x.Applied != 0 {
		t.Errorf("ignoring the issues of a relinked image = %+v, want none", x)
	}
	for _, on := range []bool{false, true} {
		set := must(c.UpdateFileHealthSettings(ctx, FileHealthSettingUpdate{CheckID: "missing-assets", ShowOnVideos: &on}))(t)
		if i := slices.IndexFunc(set, func(x FileHealthSetting) bool { return x.CheckID == "missing-assets" }); i < 0 || set[i].ShowOnVideos != on || !set[i].Enabled {
			t.Errorf("settings = %+v", set)
		}
	}
	noErr(t, c.DeleteFileHealthRun(ctx, run))
	if _, err := c.GetFileHealthRun(ctx, run); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted run = %v", err)
	}
}
