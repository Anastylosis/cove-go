package cove

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
)

// SetEntityImage uploads image (of MIME type contentType) as the entity's
// image, a group's or gallery's front one. It replaces, and Cove deletes for
// good, any image uploaded before.
func (c *Client) SetEntityImage(ctx context.Context, kind Kind, id int, image io.Reader, contentType string) error {
	return c.uploadImage(ctx, imagePath(kind, id), image, contentType)
}

func (c *Client) uploadImage(ctx context.Context, path string, image io.Reader, contentType string) error {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="image"`)
	h.Set("Content-Type", contentType)
	part, err := mw.CreatePart(h)
	if err != nil {
		return fmt.Errorf("cove: image: %w", err)
	}
	if _, err := io.Copy(part, image); err != nil {
		return fmt.Errorf("cove: image: %w", err)
	}
	if err := mw.Close(); err != nil {
		return fmt.Errorf("cove: image: %w", err)
	}
	return c.doBody(ctx, http.MethodPost, path, mw.FormDataContentType(), buf.Bytes(), nil)
}

// DeleteEntityImage removes an uploaded image; a video falls back to its
// generated cover. For most kinds Cove answers 404, so [ErrNotFound], both for
// a missing entity and for one with no uploaded image; for a performer, a
// studio, a tag or a group's front it succeeds without one. **A performer loses
// the image a scrape or import gave it too.** For a gallery it is
// [Client.ResetGalleryCover]: it forgets a chosen cover too.
func (c *Client) DeleteEntityImage(ctx context.Context, kind Kind, id int) error {
	return c.do(ctx, http.MethodDelete, imagePath(kind, id), nil, nil)
}

// EntityImage downloads the entity's image with its content type, at most
// maxSize pixels on its long side when positive. None gives [ErrNotFound]. A
// video without an upload shows its generated cover and a group its first item:
// Video.ImagePath and Group.FrontImagePath tell whether there is an upload.
func (c *Client) EntityImage(ctx context.Context, kind Kind, id, maxSize int) ([]byte, string, error) {
	return c.downloadImage(ctx, imagePath(kind, id), maxSize)
}

func (c *Client) downloadImage(ctx context.Context, path string, maxSize int) ([]byte, string, error) {
	if maxSize > 0 {
		path += fmt.Sprintf("?max=%d", maxSize)
	}
	var out rawResponse
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, "", err
	}
	return out.body, out.contentType, nil
}

// ImageSource names an image already in the library to use as an entity's
// image: one of the library's images, or a video's cover. Set one.
type ImageSource struct {
	ImageID int `json:"imageId,omitempty"`
	VideoID int `json:"videoId,omitempty"`
}

// SetEntityImageFrom makes an image already in the library the entity's image
// (performers, studios, tags, groups and galleries), without uploading it. As
// with an upload, Cove deletes the one uploaded before for good. A gallery
// takes only images it holds, or the cover of any video.
func (c *Client) SetEntityImageFrom(ctx context.Context, kind Kind, id int, src ImageSource) error {
	return c.imageFrom(ctx, imagePath(kind, id), src)
}

func (c *Client) imageFrom(ctx context.Context, path string, src ImageSource) error {
	if (src.ImageID == 0) == (src.VideoID == 0) {
		return errors.New("cove: an image source names an image or a video")
	}
	return c.do(ctx, http.MethodPut, path+"/source", src, nil)
}

// SetBackImage uploads the back image of a group or gallery, by the rules of
// [Client.SetEntityImage].
func (c *Client) SetBackImage(ctx context.Context, kind Kind, id int, image io.Reader, contentType string) error {
	return c.uploadImage(ctx, backImagePath(kind, id), image, contentType)
}

// DeleteBackImage removes the back image of a group or gallery; none gives
// [ErrNotFound].
func (c *Client) DeleteBackImage(ctx context.Context, kind Kind, id int) error {
	return c.do(ctx, http.MethodDelete, backImagePath(kind, id), nil, nil)
}

// BackImage downloads the back image of a group or gallery, as
// [Client.EntityImage].
func (c *Client) BackImage(ctx context.Context, kind Kind, id, maxSize int) ([]byte, string, error) {
	return c.downloadImage(ctx, backImagePath(kind, id), maxSize)
}

// SetGalleryBackImageFrom makes any image already in the library the
// gallery's back image, deleting the one before for good. Cove has no such
// call for groups.
func (c *Client) SetGalleryBackImageFrom(ctx context.Context, id int, src ImageSource) error {
	return c.imageFrom(ctx, backImagePath(KindGallery, id), src)
}

// SetSegmentImageFromFrame makes a frame of its video the segment's image,
// at atSec of the video, kept within the segment (its start when nil), and
// deletes the one before for good.
func (c *Client) SetSegmentImageFromFrame(ctx context.Context, id int, atSec *float64) error {
	return c.do(ctx, http.MethodPost, imagePath(KindSegment, id)+"/from-frame", map[string]*float64{"atSeconds": atSec}, nil)
}

func imagePath(kind Kind, id int) string {
	path := fmt.Sprintf("/api/%s/%d/image", kind.plural(), id)
	if kind == KindGroup {
		path += "/front"
	}
	return path
}

func backImagePath(kind Kind, id int) string {
	return fmt.Sprintf("/api/%s/%d/image/back", kind.plural(), id)
}
