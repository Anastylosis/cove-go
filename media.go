package cove

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Media names something Cove serves as bytes: a video, a thumbnail, a
// playlist. Make one with the Media functions, then read it with
// [Client.OpenMedia] or give a player its [Client.MediaURL].
type Media struct {
	path string
	err  error
}

const streamPath = "/api/stream"

func videoMedia(videoID int, rest string, v url.Values) Media {
	return Media{path: withQuery(fmt.Sprintf("%s/video/%d%s", streamPath, videoID, rest), v)}
}

func fileQuery(fileID int) url.Values {
	v := url.Values{}
	if fileID > 0 {
		v.Set("fileId", strconv.Itoa(fileID))
	}
	return v
}

// MediaVideo is a video's file as it is on disk: the primary one when fileID
// is 0.
func MediaVideo(videoID, fileID int) Media { return videoMedia(videoID, "", fileQuery(fileID)) }

// MediaAudio is an audio's file, the longest when it has several.
func MediaAudio(audioID int) Media { return Media{path: fmt.Sprintf("/api/audios/%d/stream", audioID)} }

// MediaImage is an image's file.
func MediaImage(imageID int) Media {
	return Media{path: fmt.Sprintf("%s/image/%d", streamPath, imageID)}
}

// MediaImageThumbnail is an image, at most maxSize pixels on its long side
// (Cove's own thumbnail size when 0, 64 to 4096 otherwise). One Cove cannot
// shrink, such as an SVG, comes as it is.
func MediaImageThumbnail(imageID, maxSize int) Media {
	path := fmt.Sprintf("%s/image/%d/thumbnail", streamPath, imageID)
	if maxSize > 0 {
		path += fmt.Sprintf("?max=%d", maxSize)
	}
	return Media{path: path}
}

// MediaScreenshot is a picture of a video: its cover when atSec is nil, or for
// a clip of another video the frame it starts at. For a
// time Cove has no picture of, it is the nearest frame of the sprite, else
// the cover.
func MediaScreenshot(videoID int, atSec *float64) Media {
	v := url.Values{}
	if atSec != nil {
		v.Set("seconds", formatSec(*atSec))
	}
	return videoMedia(videoID, "/screenshot", v)
}

// MediaPreview is a video's short preview clip, once generated; see
// [Client.HasPreview].
func MediaPreview(videoID int) Media { return videoMedia(videoID, "/preview", nil) }

// MediaVRCard is a VR video's cover for both eyes, once generated.
func MediaVRCard(videoID int) Media { return videoMedia(videoID, "/vr-card", nil) }

// MediaVRPreview is a VR video's preview clip for both eyes, once generated.
func MediaVRPreview(videoID int) Media { return videoMedia(videoID, "/vr-preview", nil) }

// MediaSprite is one picture of many small frames of a video, once generated.
func MediaSprite(videoID int) Media { return videoMedia(videoID, "/sprite", nil) }

// MediaSpriteVTT is the WebVTT file saying which part of [MediaSprite] is
// which time.
func MediaSpriteVTT(videoID int) Media { return videoMedia(videoID, "/vtt/thumbs", nil) }

// MediaCaption is one of a video's caption files; asVTT turns SubRip into
// WebVTT, which browsers need.
func MediaCaption(videoID, captionID int, asVTT bool) Media {
	v := url.Values{}
	if asVTT {
		v.Set("format", "vtt")
	}
	return videoMedia(videoID, fmt.Sprintf("/caption/%d", captionID), v)
}

// MediaDetectionCrop is the part of a frame or image around a detection.
// context is how much of the surroundings to show, as a multiple of the box
// (Cove's 1.8 when 0; near 1 to keep neighbours out); maxSize limits the
// long side, to 640 when 0 and 64 to 2048 otherwise.
func MediaDetectionCrop(detectionID, maxSize int, context float64) Media {
	v := url.Values{}
	if maxSize > 0 {
		v.Set("max", strconv.Itoa(maxSize))
	}
	if context > 0 {
		v.Set("context", strconv.FormatFloat(context, 'f', -1, 64))
	}
	return Media{path: withQuery(fmt.Sprintf("%s/detection/%d/crop", streamPath, detectionID), v)}
}

// TranscodeOptions picks what Cove encodes; the zero value is the primary
// file, whole, at its own size.
type TranscodeOptions struct {
	// Resolution is one of [Client.Resolutions], such as "720p". A name Cove
	// does not have makes [Client.OpenMedia] fail.
	Resolution string
	StartSec   float64
	FileID     int
}

// err refuses a resolution that Cove would answer with the full size.
func (o TranscodeOptions) err() error {
	switch o.Resolution {
	case "", "240p", "360p", "480p", "720p", "1080p", "1440p", "4K":
		return nil
	}
	return fmt.Errorf("cove: unknown resolution %q", o.Resolution)
}

func (o TranscodeOptions) query() url.Values {
	v := fileQuery(o.FileID)
	if o.StartSec > 0 {
		v.Set("start", formatSec(o.StartSec))
	}
	return v
}

// MediaTranscode is a video encoded to MP4 while it is read. Its size is not
// known and it cannot be read from an offset: use StartSec. **A clean end does
// not mean it is whole**: Cove ends it the same way when the encoder fails.
func MediaTranscode(videoID int, o TranscodeOptions) Media {
	v := o.query()
	if o.Resolution != "" {
		v.Set("resolution", o.Resolution)
	}
	m := videoMedia(videoID, "/transcode", v)
	m.err = o.err()
	return m
}

// MediaHLSMaster is the HLS playlist listing a video's resolutions, for a
// player that picks one itself.
func MediaHLSMaster(videoID, fileID int) Media {
	return videoMedia(videoID, "/hls/master.m3u8", fileQuery(fileID))
}

// MediaHLS is the HLS playlist of a video in one resolution. Cove starts
// encoding when it is asked for, so the answer can take a while.
func MediaHLS(videoID int, o TranscodeOptions) Media {
	profile := o.Resolution
	if profile == "" {
		profile = "original"
	}
	m := videoMedia(videoID, "/hls/"+url.PathEscape(profile)+".m3u8", o.query())
	m.err = o.err()
	return m
}

// MediaHLSSegment is a piece of video named in a [MediaHLS] playlist.
func MediaHLSSegment(videoID int, name string, fileID int) Media {
	return videoMedia(videoID, "/hls/segment/"+url.PathEscape(name), fileQuery(fileID))
}

// MediaFromPath is media by the server path Cove gave for it: a line of an HLS
// playlist, or a ScriptURL or StylesURL of [ExtensionUI].
func MediaFromPath(path string) Media {
	u, err := url.Parse(path)
	if err != nil || u.IsAbs() || u.Host != "" || climbs(u.Path) ||
		!strings.HasPrefix(u.Path, "/api/stream/") && !strings.HasPrefix(u.Path, "/api/extensions/") {
		return Media{err: errors.New("cove: this is not the server path of a stream or an extension's file")}
	}
	q := u.Query()
	maps.DeleteFunc(q, func(k string, _ []string) bool {
		return strings.EqualFold(k, "access_token") || strings.EqualFold(k, "share_token")
	})
	return Media{path: withQuery(u.EscapedPath(), q)}
}

func formatSec(s float64) string { return strconv.FormatFloat(s, 'f', -1, 64) }

// MediaURL is m's address, for a player or browser. It carries no
// credentials: see docs/usage.md#playing-in-a-browser-or-player. It is empty
// when [Client.OpenMedia] would refuse m.
func (c *Client) MediaURL(m Media) string {
	if m.err != nil || m.path == "" || climbs(m.path) {
		return ""
	}
	return c.baseURL + m.path
}

// MediaStream is media being read. Close it, or Cove keeps encoding for it.
type MediaStream struct {
	io.ReadCloser
	ContentType string
	Size        int64 // bytes to come, -1 when Cove does not say
}

// OpenMedia reads m from the byte offset on (0: from the start); an offset
// that Cove cannot serve is an error, and one at the end of the file a 416
// [HTTPError]. Neither the HTTP client's timeout nor
// the response limit applies: ctx covers the whole read, until Close.
// Something not there, or not generated yet, gives [ErrNotFound].
func (c *Client) OpenMedia(ctx context.Context, m Media, offset int64) (*MediaStream, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.path == "" || offset < 0 {
		return nil, errors.New("cove: reading media needs one of the Media functions and an offset from 0")
	}
	ctx = context.WithValue(ctx, noTimeout{}, true)
	path := withNonce(m.path)
	var out *MediaStream
	err := c.authed(ctx, path, func(token string) error {
		// Unasked, Go would accept gzip and hide the size.
		h := http.Header{"Accept": {"*/*"}, "Accept-Encoding": {"identity"}}
		if offset > 0 {
			h.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		resp, err := c.request(ctx, http.MethodGet, path, h, nil, token)
		if err != nil {
			return err
		}
		if offset > 0 && resp.StatusCode != http.StatusPartialContent {
			_ = resp.Body.Close()
			return errors.New("cove: this media can only be read from the start")
		}
		out = &MediaStream{ReadCloser: resp.Body, ContentType: resp.Header.Get("Content-Type"), Size: resp.ContentLength}
		return nil
	})
	return out, err
}

// HasPreview reports whether a video's preview clip has been generated.
func (c *Client) HasPreview(ctx context.Context, videoID int) (bool, error) {
	var out struct {
		Available bool `json:"available"`
	}
	return out.Available, c.do(ctx, http.MethodGet, videoMedia(videoID, "/preview/status", nil).path, nil, &out)
}

// VideoCaptions returns the captions of all of a video's files, for
// [MediaCaption].
func (c *Client) VideoCaptions(ctx context.Context, videoID int) ([]Caption, error) {
	var out []Caption
	return out, c.do(ctx, http.MethodGet, videoMedia(videoID, "/captions", nil).path, nil, &out)
}

// Resolutions returns the sizes Cove offers to encode a video's file to (the
// primary one when fileID is 0): none above its own or the limit in Cove's
// settings, so none at all for a file under 240 lines.
func (c *Client) Resolutions(ctx context.Context, videoID, fileID int) ([]string, error) {
	var out []string
	return out, c.do(ctx, http.MethodGet, videoMedia(videoID, "/resolutions", fileQuery(fileID)).path, nil, &out)
}
