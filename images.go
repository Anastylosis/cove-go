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

// SetImage uploads image (of MIME type contentType) as the entity's image. It
// replaces, and Cove deletes for good, any image uploaded before.
func (c *Client) SetImage(ctx context.Context, kind Kind, id int, image io.Reader, contentType string) error {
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
	return c.doBody(ctx, http.MethodPost, imagePath(kind, id, ""), mw.FormDataContentType(), buf.Bytes(), nil)
}

// DeleteImage removes an uploaded image; a video falls back to its generated
// cover. Cove answers 404, so [ErrNotFound], both for a missing entity and
// for one with no uploaded image.
func (c *Client) DeleteImage(ctx context.Context, kind Kind, id int) error {
	return c.do(ctx, http.MethodDelete, imagePath(kind, id, ""), nil, nil)
}

// Image downloads the entity's image with its content type, at most maxSize
// pixels on its long side when positive. None gives [ErrNotFound].
func (c *Client) Image(ctx context.Context, kind Kind, id, maxSize int) ([]byte, string, error) {
	path := imagePath(kind, id, "")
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

// SetImageFrom makes an image already in the library the entity's image
// (performers, studios and tags), without uploading it.
func (c *Client) SetImageFrom(ctx context.Context, kind Kind, id int, src ImageSource) error {
	if (src.ImageID == 0) == (src.VideoID == 0) {
		return errors.New("cove: an image source names an image or a video")
	}
	return c.do(ctx, http.MethodPut, imagePath(kind, id, "/source"), src, nil)
}

func imagePath(kind Kind, id int, rest string) string {
	return fmt.Sprintf("/api/%s/%d/image%s", kind.plural(), id, rest)
}
