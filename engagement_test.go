package cove

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestEngagementRequests(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c, got := replier(t, 200, `{"hostId":1,"isFavorite":true,"rating":80,"ratings":{"overall":80}}`)
	cases := []struct {
		do           func() error
		method, path string
		body         string
	}{
		{func() error { _, err := c.Engagement(ctx, KindVideo, 1); return err }, "GET", "/api/engagement/video/1", ""},
		{func() error { _, err := c.Ratings(ctx, KindPerformer, 2); return err }, "GET", "/api/engagement/performer/2/ratings", ""},
		{func() error { _, err := c.SetRating(ctx, KindStudio, 3, "", 80); return err }, "PUT", "/api/engagement/studio/3/rating", `{"value":80}`},
		{func() error { _, err := c.SetRating(ctx, KindVideo, 1, "story", 60); return err }, "PUT", "/api/engagement/video/1/rating", `{"aspect":"story","value":60}`},
		{func() error { _, err := c.ClearRating(ctx, KindTag, 4, ""); return err }, "PUT", "/api/engagement/tag/4/rating", `{"value":null}`},
		{func() error { _, err := c.SetFavorite(ctx, KindTag, 4, true); return err }, "PUT", "/api/engagement/tag/4/favorite", `{"isFavorite":true}`},
		{func() error { return c.RecordInteraction(ctx, "video", 1, "opendetail", nil) }, "POST", "/api/engagement/interactions", `{"hostId":1,"hostType":"video","kind":"opendetail"}`},
		{func() error {
			return c.RecordInteraction(ctx, "search", 0, "searchquery", json.RawMessage(`{"q":"a"}`))
		}, "POST", "/api/engagement/interactions", `{"hostId":null,"hostType":"search","kind":"searchquery","meta":{"q":"a"}}`},
		{func() error { _, err := c.ResetAllActivity(ctx); return err }, "POST", "/api/engagement/activity/reset-all", ""},
		{func() error { return c.RecordPlay(ctx, 1) }, "POST", "/api/videos/1/play", ""},
		{func() error { return c.RemovePlay(ctx, 1) }, "DELETE", "/api/videos/1/play", ""},
		{func() error { return c.ResetPlays(ctx, 1) }, "POST", "/api/videos/1/play/reset", ""},
		{func() error { return c.RemoveLike(ctx, KindVideo, 1) }, "DELETE", "/api/videos/1/like", ""},
		{func() error { return c.RemoveLikeAt(ctx, KindVideo, 1, at) }, "DELETE", "/api/videos/1/like/history?at=2026-01-02T03%3A04%3A05Z", ""},
		{func() error { return c.ResetLikes(ctx, KindVideo, 1) }, "POST", "/api/videos/1/like/reset", ""},
		{func() error { return c.ResetActivity(ctx, KindVideo, 1) }, "POST", "/api/videos/1/activity/reset", ""},
	}
	for i, tc := range cases {
		if err := tc.do(); err != nil {
			t.Errorf("%s %s: %v", tc.method, tc.path, err)
		}
		wantReq(t, *got, i, tc.method, tc.path, tc.body)
	}

	n, gotN := replier(t, 200, `3`)
	if c, err := n.AddLike(ctx, KindVideo, 1); err != nil || c != 3 {
		t.Errorf("AddLike = %d, %v", c, err)
	}
	_, _ = n.AddLikeAt(ctx, KindVideo, 1, at)
	wantReq(t, *gotN, 0, "POST", "/api/videos/1/like", "")
	wantReq(t, *gotN, 1, "POST", "/api/videos/1/like/historical", `{"at":"2026-01-02T03:04:05Z"}`)

	l, gotL := replier(t, 200, `[]`)
	_, _ = l.Interactions(ctx, "video", 1, 10)
	_, _ = l.Interactions(ctx, "", 0, 0)
	if _, err := l.Engagements(ctx, KindVideo, 1, 2); err != nil {
		t.Error(err)
	}
	wantReq(t, *gotL, 0, "GET", "/api/engagement/interactions?hostId=1&hostType=video&limit=10", "")
	wantReq(t, *gotL, 1, "GET", "/api/engagement/interactions", "")
	wantReq(t, *gotL, 2, "POST", "/api/engagement/batch", `{"hostIds":[1,2],"hostType":"video"}`)
	if _, err := l.Engagements(ctx, KindVideo); err == nil {
		t.Error("no ids accepted")
	}

	h, gotH := replier(t, 200, `{"playHistory":["2026-01-02T03:04:05Z"],"likeHistory":[],"sessions":[{"sessionId":"6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b","startedAt":"2026-01-02T03:04:05Z","lastSeenAt":"2026-01-02T03:04:05Z","state":"ended","mediaDurationSec":8,"totalWatchedSec":8,"isCompleted":true,"intervals":[]}]}`)
	hist, err := h.History(ctx, KindVideo, 1)
	if err != nil || len(hist.Plays) != 1 || !hist.Sessions[0].Completed {
		t.Errorf("History = %+v, %v", hist, err)
	}
	wantReq(t, *gotH, 0, "GET", "/api/videos/1/history", "")
	if KindGallery.plural() != "galleries" || KindAudio.plural() != "audios" {
		t.Error("plural paths")
	}
}

// Cove saves the nearest end of the scale for a rating off it.
func TestRatingsOffTheScaleAreRefused(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{}`)
	for _, r := range []int{-1, 101} {
		for name, err := range map[string]error{
			"SetRating":            second(c.SetRating(ctx, KindVideo, 1, "", r)),
			"BulkUpdateTags":       second(c.BulkUpdateTags(ctx, []int{1}, TagBulkUpdate{Rating: &r})),
			"BulkUpdatePerformers": second(c.BulkUpdatePerformers(ctx, []int{1}, PerformerBulkUpdate{Rating: &r})),
			"BulkUpdateStudios":    second(c.BulkUpdateStudios(ctx, []int{1}, StudioBulkUpdate{Rating: &r})),
			"BulkUpdateVideos":     second(c.BulkUpdateVideos(ctx, []int{1}, VideoBulkUpdate{Rating: &r})),
			"BulkUpdateGalleries":  second(c.BulkUpdateGalleries(ctx, []int{1}, GalleryBulkUpdate{Rating: &r})),
			"BulkUpdateImages":     second(c.BulkUpdateImages(ctx, []int{1}, ImageBulkUpdate{Rating: &r})),
			"BulkUpdateGroups":     second(c.BulkUpdateGroups(ctx, []int{1}, GroupBulkUpdate{Rating: &r})),
			"CreateGallery":        second(c.CreateGallery(ctx, GalleryCreate{Title: "a", Rating: r})),
			"CreateImage":          second(c.CreateImage(ctx, ImageCreate{Title: "a", Rating: r})),
			"CreateGroup":          second(c.CreateGroup(ctx, GroupCreate{Name: "a", Rating: r})),
			"CreateVideo":          second(c.CreateVideo(ctx, VideoCreate{Title: "a", Rating: r})),
			"CreatePerformer":      second(c.CreatePerformer(ctx, PerformerCreate{Name: "a", Rating: r})),
			"CreateStudio":         second(c.CreateStudio(ctx, StudioCreate{Name: "a", Rating: r})),
			"UpdateGallery":        second(c.UpdateGallery(ctx, 1, GalleryUpdate{Rating: &r})),
			"UpdateImage":          second(c.UpdateImage(ctx, 1, ImageUpdate{Rating: &r})),
			"UpdateGroup":          second(c.UpdateGroup(ctx, 1, GroupUpdate{Rating: &r})),
			"UpdateVideo":          second(c.UpdateVideo(ctx, 1, VideoUpdate{Rating: &r})),
			"UpdatePerformer":      second(c.UpdatePerformer(ctx, 1, PerformerUpdate{Rating: &r})),
			"UpdateStudio":         second(c.UpdateStudio(ctx, 1, StudioUpdate{Rating: &r})),
		} {
			if err == nil || !strings.Contains(err.Error(), "is not 0 to 100") {
				t.Errorf("%s with %d = %v", name, r, err)
			}
		}
	}
	if len(*got) != 0 {
		t.Errorf("%d requests sent", len(*got))
	}
}
