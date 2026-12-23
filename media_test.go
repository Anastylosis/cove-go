package cove

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMediaPaths(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, "x")
	var want []reqCase
	for _, m := range []struct {
		m    Media
		path string
	}{
		{MediaVideo(7, 0), "/api/stream/video/7"},
		{MediaVideo(7, 3), "/api/stream/video/7?fileId=3"},
		{MediaAudio(4), "/api/audios/4/stream"},
		{MediaImage(5), "/api/stream/image/5"},
		{MediaImageThumbnail(5, 0), "/api/stream/image/5/thumbnail"},
		{MediaImageThumbnail(5, 320), "/api/stream/image/5/thumbnail?max=320"},
		{MediaScreenshot(7, nil), "/api/stream/video/7/screenshot"},
		{MediaScreenshot(7, ptr(0.0)), "/api/stream/video/7/screenshot?seconds=0"},
		{MediaPreview(7), "/api/stream/video/7/preview"},
		{MediaVRCard(7), "/api/stream/video/7/vr-card"},
		{MediaVRPreview(7), "/api/stream/video/7/vr-preview"},
		{MediaSprite(7), "/api/stream/video/7/sprite"},
		{MediaSpriteVTT(7), "/api/stream/video/7/vtt/thumbs"},
		{MediaCaption(7, 2, false), "/api/stream/video/7/caption/2"},
		{MediaCaption(7, 2, true), "/api/stream/video/7/caption/2?format=vtt"},
		{MediaDetectionCrop(9, 0, 0), "/api/stream/detection/9/crop"},
		{MediaDetectionCrop(9, 200, 1.1), "/api/stream/detection/9/crop?context=1.1&max=200"},
		{MediaTranscode(7, TranscodeOptions{}), "/api/stream/video/7/transcode"},
		{MediaTranscode(7, TranscodeOptions{Resolution: "720p", StartSec: 1.5, FileID: 3}), "/api/stream/video/7/transcode?fileId=3&resolution=720p&start=1.5"},
		{MediaHLSMaster(7, 3), "/api/stream/video/7/hls/master.m3u8?fileId=3"},
		{MediaHLS(7, TranscodeOptions{}), "/api/stream/video/7/hls/original.m3u8"},
		{MediaHLS(7, TranscodeOptions{Resolution: "720p", StartSec: 60}), "/api/stream/video/7/hls/720p.m3u8?start=60"},
		{MediaHLSSegment(7, "720p_0_001.ts", 3), "/api/stream/video/7/hls/segment/720p_0_001.ts?fileId=3"},
	} {
		if u := c.MediaURL(m.m); u != c.baseURL+m.path || strings.Contains(u, "secret") {
			t.Errorf("MediaURL = %s, want %s", u, m.path)
		}
		s := must(c.OpenMedia(ctx, m.m, 0))(t)
		if b, _ := io.ReadAll(s); string(b) != "x" {
			t.Errorf("%s = %q", m.path, b)
		}
		_ = s.Close()
		want = append(want, reqCase{"GET", m.path, ""})
	}
	wantReqs(t, *got, want)
}

func TestOpenMedia(t *testing.T) {
	ctx := context.Background()
	const file = "0123456789"
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-secret" || r.Header.Get("Accept-Encoding") != "identity" {
			t.Errorf("headers = %v", r.Header)
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/transcode"):
			w.Header().Set("Content-Type", "video/mp4")
			w.(http.Flusher).Flush()
			time.Sleep(80 * time.Millisecond)
			_, _ = w.Write([]byte(file))
		case strings.HasSuffix(r.URL.Path, "/preview"):
			w.WriteHeader(404)
		default:
			w.Header().Set("Content-Type", "video/mp4")
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(file))
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	// A client with limits that a download must not be held to.
	c := NewClient(srv.URL, WithAPIToken("tok-secret"), WithMaxResponseBytes(3), WithHTTPClient(&http.Client{Timeout: 40 * time.Millisecond}))
	read := func(m Media, offset, size int64, want string) {
		t.Helper()
		s, err := c.OpenMedia(ctx, m, offset)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = s.Close() }()
		b, err := io.ReadAll(s)
		if err != nil || string(b) != want || s.Size != size || s.ContentType != "video/mp4" {
			t.Errorf("read %q, %v, size %d, %s; want %q, size %d", b, err, s.Size, s.ContentType, want, size)
		}
	}
	read(MediaVideo(7, 0), 0, 10, file)
	read(MediaVideo(7, 0), 6, 4, "6789")
	read(MediaTranscode(7, TranscodeOptions{}), 0, -1, file)

	if _, err := c.OpenMedia(ctx, MediaTranscode(7, TranscodeOptions{}), 5); err == nil {
		t.Error("a transcode was read from an offset")
	}
	if _, err := c.OpenMedia(ctx, MediaPreview(7), 0); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing media = %v", err)
	}
	if _, err := c.OpenMedia(ctx, MediaVideo(7, 0), 100); err == nil {
		t.Error("an offset past the end was accepted")
	}
	for _, m := range []Media{MediaTranscode(7, TranscodeOptions{Resolution: "4k"}), MediaHLS(7, TranscodeOptions{Resolution: "720"})} {
		if _, err := c.OpenMedia(ctx, m, 0); err == nil || c.MediaURL(m) != "" {
			t.Errorf("an unknown resolution = %v, %q", err, c.MediaURL(m))
		}
	}
	if _, err := c.OpenMedia(ctx, Media{}, 0); err == nil {
		t.Error("the zero Media was accepted")
	}
	if _, err := c.OpenMedia(ctx, MediaVideo(7, 0), -1); err == nil {
		t.Error("a negative offset was accepted")
	}
}

func TestMediaQuestions(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"available":true}`)
	if !must(c.HasPreview(ctx, 7))(t) {
		t.Error("HasPreview = false")
	}
	wantReqs(t, *got, []reqCase{{"GET", "/api/stream/video/7/preview/status", ""}})
	c, got = replier(t, 200, `[{"id":2,"languageCode":"en","captionType":"srt","filename":"a.en.srt"}]`)
	if cs := must(c.VideoCaptions(ctx, 7))(t); len(cs) != 1 || cs[0].LanguageCode != "en" {
		t.Errorf("VideoCaptions = %+v", cs)
	}
	wantReqs(t, *got, []reqCase{{"GET", "/api/stream/video/7/captions", ""}})
	c, got = replier(t, 200, `["240p","360p"]`)
	if rs := must(c.Resolutions(ctx, 7, 3))(t); len(rs) != 2 {
		t.Errorf("Resolutions = %v", rs)
	}
	wantReqs(t, *got, []reqCase{{"GET", "/api/stream/video/7/resolutions?fileId=3", ""}})
}

func TestMediaFromPath(t *testing.T) {
	c := NewClient("http://cove.test")
	for p, want := range map[string]string{
		"/api/stream/video/5/hls/segment/240p_001.ts?access_token=s&fileId=3": "http://cove.test/api/stream/video/5/hls/segment/240p_001.ts?fileId=3",
		"/api/extensions/assets/a.b/main.js?v=1":                              "http://cove.test/api/extensions/assets/a.b/main.js?v=1",
		"/api/stream/video/5?ACCESS_TOKEN=s&Share_Token=t":                    "http://cove.test/api/stream/video/5",
		"http://other.test/api/stream/video/5":                                "",
		"//other.test/api/stream/video/5":                                     "",
		"/api/stream/../users":                                                "",
		"/api/stream/%2e%2e/users":                                            "",
		"/api/users":                                                          "",
		"":                                                                    "",
	} {
		if got := c.MediaURL(MediaFromPath(p)); got != want {
			t.Errorf("%q = %q, want %q", p, got, want)
		}
	}
}
