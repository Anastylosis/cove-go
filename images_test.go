package cove

import (
	"context"
	"testing"
	"time"
)

const imageJSON = `{"id":7,"title":"T","tagIds":[1],"imagePath":"/i?access_token=s","coverPath":"/c?access_token=s","groups":[{"id":2,"name":"G","videoIndex":1}],"files":[{"id":3,"path":"/m/a","basename":"a","size":9}],"createdAt":"2026-01-02T03:04:05Z","items":[{"id":7,"imagePath":"/i?access_token=s","coverPath":"/c?access_token=s"}],"totalCount":1,"ids":[7,8],"jobId":"j-1","count":2,"fileSize":18,"duration":3.5}`

func TestImageRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, imageJSON)
	it := must(c.GetImage(ctx, 7))(t)
	if it.ID != 7 || *it.Title != "T" || it.CreatedAt.IsZero() || it.Files[0].Path != "/m/a" {
		t.Errorf("GetImage = %+v", it)
	}
	_ = must(c.CreateImage(ctx, ImageCreate{Title: "T", Date: "2026-03", TagIDs: []int{1}, Groups: []VideoGroupMember{{GroupID: 2}}}))(t)
	_ = must(c.UpdateImage(ctx, 7, ImageUpdate{Title: ptr("U"), Organized: ptr(false), TagIDs: []int{}, Rating: ptr(80), GalleryIDs: []int{5}}))(t)
	_ = must(c.ClearImageFields(ctx, 7, ImageFieldTitle, ImageFieldDate, ImageFieldStudio))(t)
	_ = must(c.BulkUpdateImages(ctx, []int{7, 8}, ImageBulkUpdate{Code: ptr("C"), TagIDs: []int{3}, TagMode: BulkAdd, Rating: ptr(0), Favorite: ptr(true), GalleryIDs: []int{5}, GalleryMode: BulkRemove, Clear: []ImageField{ImageFieldDetails}}))(t)
	its, total, err := c.FindImages(ctx, ImageFilter{PathIncludes: "p", TitleIncludes: "t", StudioIDs: []int{1}, PerformerIDs: []int{2}, TagIDs: []int{3}, GalleryIDs: []int{5},
		Criteria: map[string]any{"organizedCriterion": map[string]any{"value": true}}}, ListOptions{Page: 2, PerPage: 10})
	if err != nil || total != 1 || len(its) != 1 {
		t.Errorf("FindImages = %+v, %d, %v", its, total, err)
	}
	if all := must(c.FindAllImages(ctx, ImageFilter{}))(t); len(all) != 1 {
		t.Errorf("FindAllImages = %+v", all)
	}
	if tot := must(c.ImageTotals(ctx, ImageFilter{}))(t); tot.Count != 2 || tot.FileSize != 18 || tot.DurationSec != 3.5 {
		t.Errorf("ImageTotals = %+v", tot)
	}
	if j := must(c.RescanImage(ctx, 7))(t); j != "j-1" {
		t.Errorf("RescanImage = %q", j)
	}
	if ids := must(c.FindImageIDs(ctx, ImageFilter{}))(t); len(ids) != 2 {
		t.Errorf("FindImageIDs = %v", ids)
	}
	if j := must(c.CreateImageFromFile(ctx, "/m/a"))(t); j.ID != 7 {
		t.Errorf("CreateImageFromFile = %+v", j)
	}
	noErr(t, c.DeleteImage(ctx, 7, MediaDeletion{Files: true}))
	if j := must(c.DeleteImages(ctx, []int{7, 8}, MediaDeletion{Generated: true}))(t); j != "j-1" {
		t.Errorf("DeleteImages = %q", j)
	}
	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/images/7", ""},
		{"POST", "/api/images", `{"title":"T","date":"2026-03","organized":false,"tagIds":[1],"groupIds":[{"groupId":2,"videoIndex":0}]}`},
		{"PUT", "/api/images/7", `{"title":"U","rating":80,"organized":false,"tagIds":[],"galleryIds":[5]}`},
		{"PUT", "/api/images/7", `{"clearFields":["studioId"],"date":"","title":""}`},
		{"POST", "/api/images/bulk", `{"clearFields":["details"],"code":"C","favorite":true,"galleryIds":[5],"galleryMode":"remove","ids":[7,8],"rating":0,"tagIds":[3],"tagMode":"add"}`},
		{"POST", "/api/images/find", `{"findFilter":{"page":2,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":{"galleriesCriterion":{"value":[5],"modifier":"includes"},"organizedCriterion":{"value":true},"pathCriterion":{"value":"p","modifier":"includes"},"performersCriterion":{"value":[2],"modifier":"includes"},"studiosCriterion":{"value":[1],"modifier":"includes"},"tagsCriterion":{"value":[3],"modifier":"includes"},"titleCriterion":{"value":"t","modifier":"includes"}}}`},
		{"POST", "/api/images/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"created_at","direction":"asc"},"objectFilter":{}}`},
		{"POST", "/api/images/aggregate", ""},
		{"POST", "/api/images/7/rescan", ""},
		{"POST", "/api/images/find-ids", ""},
		{"POST", "/api/images/from-file", `{"filePath":"/m/a"}`},
		{"DELETE", "/api/images/7?deleteFile=true&deleteGenerated=false", ""},
		{"DELETE", "/api/images/bulk", `{"deleteGenerated":true,"ids":[7,8]}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	n := len(*got)
	for i, err := range []error{
		func() error { _, err := c.UpdateImage(ctx, 7, ImageUpdate{Title: ptr(" ")}); return err }(),
		func() error { _, err := c.ClearImageFields(ctx, 7, "organized"); return err }(),
		second(c.BulkUpdateImages(ctx, nil, ImageBulkUpdate{})),
		second(c.BulkUpdateImages(ctx, []int{7}, ImageBulkUpdate{Clear: []ImageField{ImageFieldTitle}})),
		second(c.BulkUpdateImages(ctx, []int{7}, ImageBulkUpdate{Details: ptr("")})),
		func() error { _, err := c.CreateImageFromFile(ctx, " "); return err }(),
		func() error { _, err := c.DeleteImages(ctx, nil, MediaDeletion{}); return err }(),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestImageLikes(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c, got := replier(t, 200, `3`)
	if n := must(c.AddLike(ctx, KindImage, 7))(t); n != 3 {
		t.Errorf("AddLike = %d", n)
	}
	_ = must(c.AddLikeAt(ctx, KindImage, 7, at))(t)
	noErr(t, c.RemoveLike(ctx, KindImage, 7))
	noErr(t, c.RemoveLikeAt(ctx, KindImage, 7, at))
	noErr(t, c.ResetLikes(ctx, KindImage, 7))
	h, gotH := replier(t, 200, `{"playHistory":[],"likeHistory":["2026-01-02T03:04:05Z"]}`)
	if hist := must(h.History(ctx, KindImage, 7))(t); len(hist.Likes) != 1 {
		t.Errorf("History = %+v", hist)
	}
	wantReq(t, *gotH, 0, "GET", "/api/images/7/history", "")
	for i, w := range []struct{ method, path string }{
		{"POST", "/api/images/7/like"},
		{"POST", "/api/images/7/like/historical"},
		{"DELETE", "/api/images/7/like"},
		{"DELETE", "/api/images/7/like/history?at=2026-01-02T03%3A04%3A05Z"},
		{"POST", "/api/images/7/like/reset"},
	} {
		wantReq(t, *got, i, w.method, w.path, "")
	}
}
