package cove

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestEntityImageRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{}`)
	for _, k := range []Kind{KindTag, KindPerformer, KindStudio} {
		noErr(t, c.SetEntityImage(ctx, k, 3, strings.NewReader("IMG"), "image/png"))
		noErr(t, c.DeleteEntityImage(ctx, k, 3))
		noErr(t, c.SetEntityImageFrom(ctx, k, 3, ImageSource{VideoID: 7}))
	}
	for i, k := range []Kind{KindTag, KindPerformer, KindStudio} {
		base := "/api/" + k.plural() + "/3/image"
		if r := (*got)[3*i]; r.method != "POST" || r.path != base || !strings.HasPrefix(r.contentType, "multipart/form-data") {
			t.Errorf("upload = %+v", r)
		}
		wantReq(t, *got, 3*i+1, "DELETE", base, "")
		wantReq(t, *got, 3*i+2, "PUT", base+"/source", `{"videoId":7}`)
	}
	front, gotF := replier(t, 200, `{}`)
	for _, k := range []Kind{KindGroup, KindGallery, KindAudio, KindText, KindSegment} {
		noErr(t, front.SetEntityImage(ctx, k, 3, strings.NewReader("IMG"), "image/png"))
		noErr(t, front.DeleteEntityImage(ctx, k, 3))
	}
	for i, base := range []string{"/api/groups/3/image/front", "/api/galleries/3/image", "/api/audios/3/image", "/api/texts/3/image", "/api/segments/3/image"} {
		wantReq(t, *gotF, 2*i, "POST", base, "")
		wantReq(t, *gotF, 2*i+1, "DELETE", base, "")
	}

	back, gotB := replier(t, 200, `{}`)
	noErr(t, back.SetEntityImageFrom(ctx, KindGroup, 3, ImageSource{ImageID: 5}))
	noErr(t, back.SetEntityImageFrom(ctx, KindGallery, 3, ImageSource{ImageID: 5}))
	noErr(t, back.SetGalleryBackImageFrom(ctx, 3, ImageSource{VideoID: 7}))
	for _, k := range []Kind{KindGroup, KindGallery} {
		noErr(t, back.SetBackImage(ctx, k, 3, strings.NewReader("IMG"), "image/png"))
		noErr(t, back.DeleteBackImage(ctx, k, 3))
	}
	noErr(t, back.SetSegmentImageFromFrame(ctx, 3, ptr(1.5)))
	noErr(t, back.SetSegmentImageFromFrame(ctx, 3, nil))
	for i, w := range []struct{ method, path, body string }{
		{"PUT", "/api/groups/3/image/front/source", `{"imageId":5}`},
		{"PUT", "/api/galleries/3/image/source", `{"imageId":5}`},
		{"PUT", "/api/galleries/3/image/back/source", `{"videoId":7}`},
		{"POST", "/api/groups/3/image/back", ""},
		{"DELETE", "/api/groups/3/image/back", ""},
		{"POST", "/api/galleries/3/image/back", ""},
		{"DELETE", "/api/galleries/3/image/back", ""},
		{"POST", "/api/segments/3/image/from-frame", `{"atSeconds":1.5}`},
		{"POST", "/api/segments/3/image/from-frame", `{"atSeconds":null}`},
	} {
		wantReq(t, *gotB, i, w.method, w.path, w.body)
	}

	if err := c.SetEntityImageFrom(ctx, KindTag, 3, ImageSource{}); err == nil {
		t.Error("an empty source accepted")
	}
	if err := c.SetEntityImageFrom(ctx, KindTag, 3, ImageSource{ImageID: 1, VideoID: 2}); err == nil {
		t.Error("two sources accepted")
	}

	img := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("max") != "" && r.URL.Query().Get("max") != "320" {
			t.Errorf("max = %q", r.URL.Query().Get("max"))
		}
		w.Header().Set("Content-Type", "image/webp")
		_, _ = w.Write([]byte("WEBP"))
	})
	for _, k := range []Kind{KindVideo, KindTag, KindPerformer, KindStudio, KindGroup, KindGallery, KindAudio, KindText, KindSegment} {
		b, ct, err := img.EntityImage(ctx, k, 3, 320)
		if err != nil || string(b) != "WEBP" || ct != "image/webp" {
			t.Errorf("Image(%s) = %q, %q, %v", k, b, ct, err)
		}
	}
	for _, k := range []Kind{KindGroup, KindGallery} {
		if b, ct, err := img.BackImage(ctx, k, 3, 320); err != nil || string(b) != "WEBP" || ct != "image/webp" {
			t.Errorf("BackImage(%s) = %q, %q, %v", k, b, ct, err)
		}
	}
	if _, _, err := img.EntityImage(ctx, KindVideo, 3, 0); err != nil {
		t.Error(err)
	}
}
