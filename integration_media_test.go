//go:build integration || integration_rw

package cove

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func readMedia(t *testing.T, c *Client, m Media, offset int64, contentType string) []byte {
	t.Helper()
	s, err := c.OpenMedia(context.Background(), m, offset)
	if err != nil {
		t.Fatalf("%s: %v", c.MediaURL(m), err)
	}
	defer func() { _ = s.Close() }()
	b, err := io.ReadAll(s)
	if err != nil || len(b) == 0 || !strings.HasPrefix(s.ContentType, contentType) || (s.Size >= 0 && s.Size != int64(len(b))) {
		t.Errorf("%s = %d bytes of %d, %s, %v; want %s", c.MediaURL(m), len(b), s.Size, s.ContentType, err, contentType)
	}
	return b
}

func TestIntegrationMedia(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	clip := s.clip(s.host, "clip.mp4")
	if err := os.WriteFile(filepath.Join(s.host, "clip.en.srt"), []byte("1\n00:00:01,000 --> 00:00:02,000\nhello\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	s.scan(ctx, s.box)
	v := s.video(ctx, s.box+"/clip.mp4")

	if _, err := c.OpenMedia(ctx, MediaSprite(v.ID), 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("a sprite not generated = %v, want ErrNotFound", err)
	}
	job, err := c.StartGenerate(ctx, GenerateOptions{VideoIDs: []int{v.ID}, Thumbnails: true, Previews: true, Sprites: true})
	waitJob(t, c, job, err)

	disk, err := os.ReadFile(filepath.Join(s.host, filepath.Base(clip)))
	noErr(t, err)
	if b := readMedia(t, c, MediaVideo(v.ID, v.Files[0].ID), 0, "video/mp4"); !bytes.Equal(b, disk) {
		t.Errorf("the video read is %d bytes, not the %d on disk", len(b), len(disk))
	}
	if b := readMedia(t, c, MediaVideo(v.ID, 0), 1000, "video/mp4"); !bytes.Equal(b, disk[1000:]) {
		t.Error("the video from an offset is not the file's rest")
	}
	if !must(c.HasPreview(ctx, v.ID))(t) {
		t.Error("HasPreview = false after generating")
	}
	readMedia(t, c, MediaPreview(v.ID), 0, "video/mp4")
	readMedia(t, c, MediaSprite(v.ID), 0, "image/jpeg")
	if b := readMedia(t, c, MediaSpriteVTT(v.ID), 0, "text/vtt"); !bytes.HasPrefix(b, []byte("WEBVTT")) {
		t.Errorf("sprite VTT = %.40q", b)
	}
	readMedia(t, c, MediaScreenshot(v.ID, nil), 0, "image/")
	readMedia(t, c, MediaScreenshot(v.ID, ptr(2.0)), 0, "image/")
	for _, m := range []Media{MediaVRCard(v.ID), MediaVRPreview(v.ID)} {
		if _, err := c.OpenMedia(ctx, m, 0); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s of a flat video = %v, want ErrNotFound", c.MediaURL(m), err)
		}
	}

	cs := must(c.VideoCaptions(ctx, v.ID))(t)
	if len(cs) != 1 || cs[0].LanguageCode != "en" {
		t.Fatalf("VideoCaptions = %+v", cs)
	}
	if b := readMedia(t, c, MediaCaption(v.ID, cs[0].ID, false), 0, "application/x-subrip"); !bytes.HasPrefix(b, []byte("1\n")) {
		t.Errorf("caption = %q", b)
	}
	if b := readMedia(t, c, MediaCaption(v.ID, cs[0].ID, true), 0, "text/vtt"); !bytes.HasPrefix(b, []byte("WEBVTT")) {
		t.Errorf("caption as WebVTT = %q", b)
	}

	itTranscodes(t, c, v.ID)

	// The address alone lets nobody in.
	resp, err := http.Get(c.MediaURL(MediaVideo(v.ID, 0)))
	noErr(t, err)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("the bare address = %s, want a 401", resp.Status)
	}

	im := s.image(ctx, "m.jpg")
	readMedia(t, c, MediaImage(im.ID), 0, "image/jpeg")
	readMedia(t, c, MediaImageThumbnail(im.ID, 64), 0, "image/")
	au := must(c.CreateAudioFromFile(ctx, s.file("m.wav", noiseWAV())))(t)
	t.Cleanup(func() { _ = c.DeleteAudio(context.Background(), au.ID, MediaDeletion{Files: true}) })
	readMedia(t, c, MediaAudio(au.ID), 10, "audio/")

	d := must(c.CreateDetection(ctx, KindVideo, v.ID, DetectionDefinition{ObservedAtSec: ptr(1.0), FrameWidth: 640, FrameHeight: 360,
		Class: "face", Score: 0.9, X: 100, Y: 100, W: 80, H: 80, SourceKey: "cove-go-it"}))(t)
	readMedia(t, c, MediaDetectionCrop(d.ID, 100, 1), 0, "image/jpeg")
}

func itTranscodes(t *testing.T, c *Client, video int) {
	t.Helper()
	ctx := context.Background()
	rs := must(c.Resolutions(ctx, video, 0))(t)
	if !slices.Contains(rs, "240p") {
		t.Fatalf("Resolutions = %v", rs)
	}
	low := TranscodeOptions{Resolution: "240p"}
	whole := readMedia(t, c, MediaTranscode(video, low), 0, "video/mp4")
	low.StartSec = 6
	if b := readMedia(t, c, MediaTranscode(video, low), 0, "video/mp4"); len(b) >= len(whole) {
		t.Errorf("a transcode from 6 s is %d bytes, the whole %d", len(b), len(whole))
	}
	if _, err := c.OpenMedia(ctx, MediaTranscode(video, low), 10); err == nil {
		t.Error("a transcode was read from an offset")
	}
	const m3u8 = "application/vnd.apple.mpegurl"
	if b := readMedia(t, c, MediaHLSMaster(video, 0), 0, m3u8); !bytes.Contains(b, []byte("240p.m3u8")) {
		t.Errorf("master playlist = %s", b)
	}
	list := string(readMedia(t, c, MediaHLS(video, TranscodeOptions{Resolution: "240p"}), 0, m3u8))
	_, seg, ok := strings.Cut(list, "/hls/segment/")
	if !ok {
		t.Fatalf("playlist = %s", list)
	}
	seg, _, _ = strings.Cut(strings.Fields(seg)[0], "?")
	readMedia(t, c, MediaHLSSegment(video, seg, 0), 0, "video/mp2t")
	for line := range strings.Lines(list) {
		if strings.HasPrefix(line, "/") {
			readMedia(t, c, MediaFromPath(strings.TrimSpace(line)), 0, "video/mp2t")
			break
		}
	}
}
