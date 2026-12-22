package cove

import (
	"context"
	"testing"
)

const galleryJSON = `{"id":7,"title":"T","tagIds":[1],"imagePath":"/i?access_token=s","coverPath":"/c?access_token=s","groups":[{"id":2,"name":"G","videoIndex":1}],"files":[{"id":3,"path":"/m/a","basename":"a","size":9}],"createdAt":"2026-01-02T03:04:05Z","items":[{"id":7,"imagePath":"/i?access_token=s","coverPath":"/c?access_token=s"}],"totalCount":1,"ids":[7,8],"jobId":"j-1","count":2,"fileSize":18,"duration":3.5}`

func TestGalleryRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, galleryJSON)
	it := must(c.GetGallery(ctx, 7))(t)
	if it.ID != 7 || *it.Title != "T" || it.CreatedAt.IsZero() || it.Files[0].Path != "/m/a" || *it.CoverPath != "/c" {
		t.Errorf("GetGallery = %+v", it)
	}
	_ = must(c.CreateGallery(ctx, GalleryCreate{Title: "T", Date: "2026-03", TagIDs: []int{1}, VideoIDs: []int{4}}))(t)
	_ = must(c.UpdateGallery(ctx, 7, GalleryUpdate{Title: ptr("U"), Organized: ptr(false), TagIDs: []int{}, Photographer: ptr("P")}))(t)
	_ = must(c.ClearGalleryFields(ctx, 7, GalleryFieldTitle, GalleryFieldDate, GalleryFieldStudio))(t)
	_ = must(c.BulkUpdateGalleries(ctx, []int{7, 8}, GalleryBulkUpdate{Code: ptr("C"), TagIDs: []int{3}, TagMode: BulkAdd, Clear: []GalleryField{GalleryFieldDetails}}))(t)
	its, total, err := c.FindGalleries(ctx, GalleryFilter{PathIncludes: "p", TitleIncludes: "t", StudioIDs: []int{1}, PerformerIDs: []int{2}, TagIDs: []int{3},
		Criteria: map[string]any{"organizedCriterion": map[string]any{"value": true}}}, ListOptions{Page: 2, PerPage: 10})
	if err != nil || total != 1 || len(its) != 1 || *its[0].CoverPath != "/c" {
		t.Errorf("FindGalleries = %+v, %d, %v", its, total, err)
	}
	if all := must(c.FindAllGalleries(ctx, GalleryFilter{}))(t); len(all) != 1 {
		t.Errorf("FindAllGalleries = %+v", all)
	}
	if tot := must(c.GalleryTotals(ctx, GalleryFilter{}))(t); tot.Count != 2 || tot.FileSize != 18 || tot.DurationSec != 3.5 {
		t.Errorf("GalleryTotals = %+v", tot)
	}
	if j := must(c.RescanGallery(ctx, 7))(t); j != "j-1" {
		t.Errorf("RescanGallery = %q", j)
	}
	noErr(t, c.DeleteGallery(ctx, 7))
	if j := must(c.DeleteGalleries(ctx, []int{7, 8}))(t); j != "j-1" {
		t.Errorf("DeleteGalleries = %q", j)
	}
	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/galleries/7", ""},
		{"POST", "/api/galleries", `{"title":"T","date":"2026-03","organized":false,"tagIds":[1],"videoIds":[4]}`},
		{"PUT", "/api/galleries/7", `{"title":"U","photographer":"P","organized":false,"tagIds":[]}`},
		{"PUT", "/api/galleries/7", `{"clearFields":["studioId"],"date":"","title":""}`},
		{"POST", "/api/galleries/bulk", `{"clearFields":["details"],"code":"C","ids":[7,8],"tagIds":[3],"tagMode":"add"}`},
		{"POST", "/api/galleries/find", `{"findFilter":{"page":2,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":{"organizedCriterion":{"value":true},"pathCriterion":{"value":"p","modifier":"includes"},"performersCriterion":{"value":[2],"modifier":"includes"},"studiosCriterion":{"value":[1],"modifier":"includes"},"tagsCriterion":{"value":[3],"modifier":"includes"},"titleCriterion":{"value":"t","modifier":"includes"}}}`},
		{"POST", "/api/galleries/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"created_at","direction":"asc"},"objectFilter":{}}`},
		{"POST", "/api/galleries/aggregate", ""},
		{"POST", "/api/galleries/7/rescan", ""},
		{"DELETE", "/api/galleries/7", ""},
		{"DELETE", "/api/galleries/bulk", `{"ids":[7,8]}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	n := len(*got)
	for i, err := range []error{
		func() error { _, err := c.UpdateGallery(ctx, 7, GalleryUpdate{Title: ptr(" ")}); return err }(),
		func() error { _, err := c.ClearGalleryFields(ctx, 7, "organized"); return err }(),
		second(c.BulkUpdateGalleries(ctx, nil, GalleryBulkUpdate{})),
		second(c.BulkUpdateGalleries(ctx, []int{7}, GalleryBulkUpdate{Clear: []GalleryField{GalleryFieldTitle}})),
		second(c.BulkUpdateGalleries(ctx, []int{7}, GalleryBulkUpdate{Details: ptr("")})),
		func() error { _, err := c.DeleteGalleries(ctx, nil); return err }(),
		func() error { _, err := c.AddGalleryImages(ctx, 7); return err }(),
		func() error { _, err := c.CreateGalleryChapter(ctx, 7, "", 0); return err }(),
		func() error {
			_, err := c.UpdateGalleryChapter(ctx, 7, 1, GalleryChapterUpdate{Title: ptr("")})
			return err
		}(),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestGalleryContents(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"added":2,"id":3,"title":"C","imageIndex":4,"galleryId":7}`)
	if n := must(c.AddGalleryImages(ctx, 7, 1, 2))(t); n != 2 {
		t.Errorf("AddGalleryImages = %d", n)
	}
	_ = must(c.RemoveGalleryImages(ctx, 7, 1))(t)
	noErr(t, c.SetGalleryCover(ctx, 7, 2))
	noErr(t, c.ResetGalleryCover(ctx, 7))
	if ch := must(c.CreateGalleryChapter(ctx, 7, "C", 4))(t); ch.ID != 3 || ch.ImageIndex != 4 {
		t.Errorf("CreateGalleryChapter = %+v", ch)
	}
	_ = must(c.UpdateGalleryChapter(ctx, 7, 3, GalleryChapterUpdate{ImageIndex: ptr(0)}))(t)
	noErr(t, c.DeleteGalleryChapter(ctx, 7, 3))
	for i, w := range []struct{ method, path, body string }{
		{"POST", "/api/galleries/7/images", `{"imageIds":[1,2]}`},
		{"DELETE", "/api/galleries/7/images", `{"imageIds":[1]}`},
		{"PUT", "/api/galleries/7/cover", `{"imageId":2}`},
		{"DELETE", "/api/galleries/7/cover", ""},
		{"POST", "/api/galleries/7/chapters", `{"imageIndex":4,"title":"C"}`},
		{"PUT", "/api/galleries/7/chapters/3", `{"imageIndex":0}`},
		{"DELETE", "/api/galleries/7/chapters/3", ""},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	l, gotL := replier(t, 200, `[{"id":3,"title":"C"}]`)
	if chs := must(l.GalleryChapters(ctx, 7))(t); len(chs) != 1 || chs[0].Title != "C" {
		t.Errorf("GalleryChapters = %+v", chs)
	}
	wantReq(t, *gotL, 0, "GET", "/api/galleries/7/chapters", "")
	n, gotN := replier(t, 200, `5`)
	if k := must(n.GalleryLikes(ctx, 7))(t); k != 5 {
		t.Errorf("GalleryLikes = %d", k)
	}
	b, _, err := n.GalleryCover(ctx, 7, 320)
	if err != nil || string(b) != "5" {
		t.Errorf("GalleryCover = %q, %v", b, err)
	}
	wantReq(t, *gotN, 0, "GET", "/api/galleries/7/like-count", "")
	wantReq(t, *gotN, 1, "GET", "/api/galleries/7/cover?max=320", "")
}
