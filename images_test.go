package cove

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestImageRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{}`)
	for _, k := range []Kind{KindTag, KindPerformer, KindStudio} {
		noErr(t, c.SetImage(ctx, k, 3, strings.NewReader("IMG"), "image/png"))
		noErr(t, c.DeleteImage(ctx, k, 3))
		noErr(t, c.SetImageFrom(ctx, k, 3, ImageSource{VideoID: 7}))
	}
	for i, k := range []Kind{KindTag, KindPerformer, KindStudio} {
		base := "/api/" + k.plural() + "/3/image"
		if r := (*got)[3*i]; r.method != "POST" || r.path != base || !strings.HasPrefix(r.contentType, "multipart/form-data") {
			t.Errorf("upload = %+v", r)
		}
		wantReq(t, *got, 3*i+1, "DELETE", base, "")
		wantReq(t, *got, 3*i+2, "PUT", base+"/source", `{"videoId":7}`)
	}
	if err := c.SetImageFrom(ctx, KindTag, 3, ImageSource{}); err == nil {
		t.Error("an empty source accepted")
	}
	if err := c.SetImageFrom(ctx, KindTag, 3, ImageSource{ImageID: 1, VideoID: 2}); err == nil {
		t.Error("two sources accepted")
	}

	img := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("max") != "" && r.URL.Query().Get("max") != "320" {
			t.Errorf("max = %q", r.URL.Query().Get("max"))
		}
		w.Header().Set("Content-Type", "image/webp")
		_, _ = w.Write([]byte("WEBP"))
	})
	for _, k := range []Kind{KindVideo, KindTag, KindPerformer, KindStudio} {
		b, ct, err := img.Image(ctx, k, 3, 320)
		if err != nil || string(b) != "WEBP" || ct != "image/webp" {
			t.Errorf("Image(%s) = %q, %q, %v", k, b, ct, err)
		}
	}
	if _, _, err := img.Image(ctx, KindVideo, 3, 0); err != nil {
		t.Error(err)
	}
}
