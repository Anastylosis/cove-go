//go:build integration || integration_rw

package cove

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestIntegrationGalleries(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	name := "cove-go-it-" + randHex(3)
	a, b := s.image(ctx, "a.jpg"), s.image(ctx, "b.jpg")
	video := rigVideos(t, c, 1)[0].ID

	g := must(c.CreateGallery(ctx, GalleryCreate{Title: name, Date: "2026", Photographer: "P", Code: "C", URLs: []string{"https://g.test/1"}}))(t)
	t.Cleanup(func() { _ = c.DeleteGallery(context.Background(), g.ID) })
	if *g.Title != name || *g.Date != "2026" || len(g.URLs) != 1 || g.CoverPath != nil {
		t.Errorf("created gallery = %+v", g)
	}
	if _, _, err := c.GalleryCover(ctx, g.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("cover of an empty gallery = %v", err)
	}
	if n := must(c.AddGalleryImages(ctx, g.ID, a.ID, b.ID))(t); n != 2 {
		t.Errorf("added %d images", n)
	}
	if n := must(c.AddGalleryImages(ctx, g.ID, a.ID))(t); n != 0 {
		t.Errorf("added an image twice: %d", n)
	}
	if ims, total, err := c.FindImages(ctx, ImageFilter{GalleryIDs: []int{g.ID}}, ListOptions{PerPage: 10}); err != nil || total != 2 {
		t.Errorf("images of the gallery = %+v, %d, %v", ims, total, err)
	}

	noErr(t, c.SetGalleryCover(ctx, g.ID, b.ID))
	got := must(c.GetGallery(ctx, g.ID))(t)
	if got.ImageCount != 2 || got.CoverImageID == nil || *got.CoverImageID != b.ID || got.CoverPath == nil || strings.Contains(*got.CoverPath, "access_token") {
		t.Errorf("gallery with a cover = %+v", got)
	}
	if img, ct, err := c.GalleryCover(ctx, g.ID, 0); err != nil || len(img) == 0 || !strings.HasPrefix(ct, "image/") {
		t.Errorf("GalleryCover = %d bytes, %q, %v", len(img), ct, err)
	}
	noErr(t, c.ResetGalleryCover(ctx, g.ID))
	noErr(t, c.SetEntityImageFrom(ctx, KindGallery, g.ID, ImageSource{VideoID: video}))
	if img, _, err := c.EntityImage(ctx, KindGallery, g.ID, 0); err != nil || len(img) == 0 {
		t.Errorf("gallery image from a video = %d bytes, %v", len(img), err)
	}
	noErr(t, c.SetEntityImage(ctx, KindGallery, g.ID, bytes.NewReader(tinyJPEG(t)), "image/jpeg"))
	noErr(t, c.DeleteEntityImage(ctx, KindGallery, g.ID))
	noErr(t, c.SetGalleryBackImageFrom(ctx, g.ID, ImageSource{ImageID: a.ID}))
	if img, _, err := c.BackImage(ctx, KindGallery, g.ID, 0); err != nil || len(img) == 0 {
		t.Errorf("gallery back image = %d bytes, %v", len(img), err)
	}
	noErr(t, c.SetBackImage(ctx, KindGallery, g.ID, bytes.NewReader(tinyJPEG(t)), "image/jpeg"))
	noErr(t, c.DeleteBackImage(ctx, KindGallery, g.ID))

	ch := must(c.CreateGalleryChapter(ctx, g.ID, "one", 1))(t)
	if up := must(c.UpdateGalleryChapter(ctx, g.ID, ch.ID, GalleryChapterUpdate{Title: ptr("two"), ImageIndex: ptr(0)}))(t); up.Title != "two" || up.ImageIndex != 0 {
		t.Errorf("updated chapter = %+v", up)
	}
	if chs := must(c.GalleryChapters(ctx, g.ID))(t); len(chs) != 1 || chs[0].Title != "two" {
		t.Errorf("chapters = %+v", chs)
	}
	noErr(t, c.DeleteGalleryChapter(ctx, g.ID, ch.ID))

	_ = must(c.AddLike(ctx, KindImage, a.ID))(t)
	if n := must(c.GalleryLikes(ctx, g.ID))(t); n != 1 {
		t.Errorf("gallery likes = %d, want its image's 1", n)
	}
	u := must(c.UpdateGallery(ctx, g.ID, GalleryUpdate{Details: ptr("D"), Organized: ptr(true), VideoIDs: []int{video}, URLs: []string{}}))(t)
	if *u.Details != "D" || !u.Organized || len(u.VideoIDs) != 1 || len(u.URLs) != 0 {
		t.Errorf("updated gallery = %+v", u)
	}
	if gs, total, err := c.FindGalleries(ctx, GalleryFilter{TitleIncludes: name}, ListOptions{PerPage: 10}); err != nil || total != 1 || gs[0].ID != g.ID {
		t.Errorf("FindGalleries = %+v, %d, %v", gs, total, err)
	}
	if tot := must(c.GalleryTotals(ctx, GalleryFilter{TitleIncludes: name}))(t); tot.Count != 1 {
		t.Errorf("GalleryTotals = %+v", tot)
	}
	_ = must(c.BulkUpdateGalleries(ctx, []int{g.ID}, GalleryBulkUpdate{Rating: ptr(60), Clear: []GalleryField{GalleryFieldPhotographer}}))(t)
	cl := must(c.ClearGalleryFields(ctx, g.ID, galleryClearable...))(t)
	if cl.Title != nil || cl.Code != nil || cl.Details != nil || cl.Photographer != nil || cl.Date != nil || cl.StudioID != nil {
		t.Errorf("cleared gallery = %+v", cl)
	}
	var he *HTTPError
	if _, err := c.RescanGallery(ctx, g.ID); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("rescan of a gallery made by hand = %v, want a 400", err)
	}
	if n := must(c.RemoveGalleryImages(ctx, g.ID, a.ID))(t); n != 1 {
		t.Errorf("removed %d images", n)
	}
	other := must(c.CreateGallery(ctx, GalleryCreate{Title: name + " 2"}))(t)
	job, err := c.DeleteGalleries(ctx, []int{other.ID})
	waitJob(t, c, job, err)
	noErr(t, c.DeleteGallery(ctx, g.ID))
	for _, id := range []int{g.ID, other.ID} {
		if _, err := c.GetGallery(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleted gallery %d = %v", id, err)
		}
	}
	_ = must(c.GetImage(ctx, b.ID))(t) // its images stay
}
