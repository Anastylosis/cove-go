//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestIntegrationBookmarks(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	tag := must(c.CreateTag(ctx, TagCreate{Name: "cove-go-it-" + randHex(3)}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })

	b := must(c.SetBookmark(ctx, KindTag, tag.ID, true))(t)
	if !b.Saved || b.CreatedAt == nil || b.HostID != tag.ID {
		t.Errorf("SetBookmark = %+v", b)
	}
	if again := must(c.SetBookmark(ctx, KindTag, tag.ID, true))(t); again.CreatedAt.Sub(*b.CreatedAt).Abs().Milliseconds() > 0 {
		t.Errorf("a second bookmark is dated %v, want %v", again.CreatedAt, b.CreatedAt)
	}
	if bs := must(c.Bookmarks(ctx))(t); !slices.ContainsFunc(bs, func(x Bookmark) bool { return x.HostType == KindTag && x.HostID == tag.ID && x.Saved }) {
		t.Errorf("Bookmarks = %+v", bs)
	}
	if bs := must(c.BookmarkStates(ctx, KindTag, tag.ID, tag.ID, 1<<30))(t); len(bs) != 2 || !bs[0].Saved || bs[1].Saved {
		t.Errorf("BookmarkStates = %+v", bs)
	}
	if b := must(c.SetBookmark(ctx, KindTag, tag.ID, false))(t); b.Saved || b.CreatedAt != nil {
		t.Errorf("a removed bookmark = %+v", b)
	}
	if _, err := c.SetBookmark(ctx, KindTag, 1<<30, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("bookmarking a missing tag = %v, want ErrNotFound", err)
	}
}

func TestIntegrationPlayback(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	video := rigVideos(t, c, 1)[0].ID
	// ResetActivity would leave the play and completion counts.
	_ = must(c.ResetAllActivity(ctx))(t)
	t.Cleanup(func() { _, _ = c.ResetAllActivity(context.Background()) })

	r := PlaybackReport{HostType: KindVideo, HostID: video, MediaDurationSec: 10, PositionSec: ptr(3.0), State: PlaybackActive, Intervals: []SpanInterval{{0, 3}}}
	noErr(t, c.RecordPlayback(ctx, r))
	if e := must(c.Engagement(ctx, KindVideo, video))(t); e.ResumeTime != 3 || e.CompleteCount != 0 {
		t.Errorf("engagement after the first report = %+v", e)
	}
	r.PositionSec, r.Intervals = nil, []SpanInterval{{2, 20}} // overlaps, and runs past the end
	noErr(t, c.RecordPlayback(ctx, r))
	if e := must(c.Engagement(ctx, KindVideo, video))(t); e.ResumeTime != 3 {
		t.Errorf("a negative position changed the resume time to %v", e.ResumeTime)
	}
	r.State, r.PositionSec, r.Intervals = PlaybackEnded, ptr(10.0), nil
	noErr(t, c.RecordPlayback(ctx, r))
	if e := must(c.Engagement(ctx, KindVideo, video))(t); e.ResumeTime != 0 || e.CompleteCount != 1 || e.PlayCount != 1 {
		t.Errorf("engagement after the end = %+v", e)
	}
	h := must(c.History(ctx, KindVideo, video))(t)
	if len(h.Sessions) != 1 || h.Sessions[0].TotalWatchedSec != 10 || !h.Sessions[0].Completed || h.Sessions[0].State != string(PlaybackEnded) {
		t.Errorf("sessions = %+v, want one of 10 seconds", h.Sessions)
	}
	noErr(t, c.RecordPlay(ctx, video))
	noErr(t, c.RemovePlay(ctx, video)) // takes the session with it, though the play had none
	if h := must(c.History(ctx, KindVideo, video))(t); len(h.Sessions) != 0 {
		t.Errorf("sessions after RemovePlay = %+v", h.Sessions)
	}
	if err := c.RecordPlayback(ctx, PlaybackReport{HostType: KindVideo, HostID: 1 << 30, State: PlaybackActive}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing video = %v, want ErrNotFound", err)
	}
}
