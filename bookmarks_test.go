package cove

import (
	"context"
	"regexp"
	"testing"
)

func TestBookmarkRequests(t *testing.T) {
	ctx := context.Background()
	l, gotL := replier(t, 200, `[{"hostType":"tag","hostId":4,"createdAt":"2026-12-20T20:00:37.4480547Z"}]`)
	if bs := must(l.Bookmarks(ctx))(t); len(bs) != 1 || !bs[0].Saved || bs[0].HostType != KindTag || bs[0].CreatedAt.IsZero() {
		t.Errorf("Bookmarks = %+v", bs)
	}
	if bs := must(l.BookmarkStates(ctx, KindTag, 4, 5))(t); bs[0].Saved {
		t.Errorf("BookmarkStates = %+v", bs)
	}
	if _, err := l.BookmarkStates(ctx, KindTag); err == nil {
		t.Error("no ids accepted")
	}
	wantReqs(t, *gotL, []reqCase{
		{"GET", "/api/me/bookmarks", ""},
		{"POST", "/api/me/bookmarks/batch", `{"hostIds":[4,5],"hostType":"tag"}`},
	})
	c, got := replier(t, 200, `{"hostType":"video","hostId":7,"saved":false,"createdAt":null}`)
	if b := must(c.SetBookmark(ctx, KindVideo, 7, false))(t); b.Saved || b.CreatedAt != nil {
		t.Errorf("SetBookmark = %+v", b)
	}
	wantReqs(t, *got, []reqCase{{"POST", "/api/me/bookmarks", `{"hostId":7,"hostType":"video","saved":false}`}})
}

func TestRecordPlayback(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 204, "")
	const id = "db1da0a1-6792-4695-a993-802cee1d71a3"
	noErr(t, c.RecordPlayback(ctx, PlaybackReport{HostType: KindVideo, HostID: 7, MediaDurationSec: 60, PositionSec: ptr(12.0), State: PlaybackPaused,
		Intervals: []SpanInterval{{2, 12}}, SessionID: id, Muted: ptr(false)}))
	noErr(t, c.RecordPlayback(ctx, PlaybackReport{HostType: KindVideo, HostID: 7, State: PlaybackActive}))
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/playback/intervals", `{"hostType":"video","hostId":7,"mediaDurationSec":60,"currentPositionSec":12,"state":"paused","intervals":[{"startSec":2,"endSec":12}],"sessionId":"` + id + `","muted":false}`},
		{"POST", "/api/playback/intervals", ""},
	})
	if !regexp.MustCompile(`"currentPositionSec":-1,.*"intervals":\[\],"sessionId":"[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}"`).Match((*got)[1].body) {
		t.Errorf("second report = %s", (*got)[1].body)
	}
	for _, r := range []PlaybackReport{
		{HostType: KindVideo, HostID: 7},
		{HostType: KindVideo, HostID: 7, State: PlaybackActive, PositionSec: ptr(-1.0)},
		{HostType: KindVideo, HostID: 7, State: "playing"},
		{HostType: KindVideo, HostID: 7, State: PlaybackEnded, Intervals: []SpanInterval{{5, 5}}},
		{HostType: KindVideo, HostID: 7, State: PlaybackEnded, Intervals: []SpanInterval{{-5, 0}}},
	} {
		if c.RecordPlayback(ctx, r) == nil {
			t.Errorf("accepted %+v", r)
		}
	}
	if len(*got) != 2 {
		t.Error("refused reports were sent")
	}
}
