package cove

import (
	"context"
	"testing"
	"time"
)

const textJSON = `{"id":7,"title":"T","tagIds":[1],"imagePath":"/i?access_token=s","coverPath":"/c?access_token=s","groups":[{"id":2,"name":"G","videoIndex":1}],"files":[{"id":3,"path":"/m/a","basename":"a","size":9}],"createdAt":"2026-01-02T03:04:05Z","items":[{"id":7,"imagePath":"/i?access_token=s","coverPath":"/c?access_token=s"}],"totalCount":1,"ids":[7,8],"jobId":"j-1","count":2,"fileSize":18,"duration":3.5}`

func TestTextRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, textJSON)
	it := must(c.GetText(ctx, 7))(t)
	if it.ID != 7 || *it.Title != "T" || it.CreatedAt.IsZero() || it.Files[0].Path != "/m/a" || *it.ImagePath != "/i" || it.Groups[0].ID != 2 {
		t.Errorf("GetText = %+v", it)
	}
	_ = must(c.CreateText(ctx, TextCreate{Title: "T", Date: "2026-03", TagIDs: []int{1}, Groups: []VideoGroupMember{{GroupID: 2}}}))(t)
	_ = must(c.UpdateText(ctx, 7, TextUpdate{Title: ptr("U"), Organized: ptr(false), TagIDs: []int{}}))(t)
	_ = must(c.ClearTextFields(ctx, 7, TextFieldTitle, TextFieldDate, TextFieldStudio))(t)
	_ = must(c.BulkUpdateTexts(ctx, []int{7, 8}, TextBulkUpdate{Code: ptr("C"), TagIDs: []int{3}, TagMode: BulkAdd, Clear: []TextField{TextFieldDetails}}))(t)
	its, total, err := c.FindTexts(ctx, TextFilter{PathIncludes: "p", TitleIncludes: "t", StudioIDs: []int{1}, PerformerIDs: []int{2}, TagIDs: []int{3}, GroupIDs: []int{4},
		Criteria: map[string]any{"organizedCriterion": map[string]any{"value": true}}}, ListOptions{Page: 2, PerPage: 10})
	if err != nil || total != 1 || len(its) != 1 || *its[0].ImagePath != "/i" {
		t.Errorf("FindTexts = %+v, %d, %v", its, total, err)
	}
	if all := must(c.FindAllTexts(ctx, TextFilter{}))(t); len(all) != 1 {
		t.Errorf("FindAllTexts = %+v", all)
	}
	if tot := must(c.TextTotals(ctx, TextFilter{}))(t); tot.Count != 2 || tot.FileSize != 18 || tot.DurationSec != 3.5 {
		t.Errorf("TextTotals = %+v", tot)
	}
	if j := must(c.RescanText(ctx, 7))(t); j != "j-1" {
		t.Errorf("RescanText = %q", j)
	}
	if j := must(c.CreateTextFromFile(ctx, "/m/a"))(t); j.ID != 7 {
		t.Errorf("CreateTextFromFile = %+v", j)
	}
	noErr(t, c.DeleteText(ctx, 7, MediaDeletion{Files: true}))
	if j := must(c.DeleteTexts(ctx, []int{7, 8}, MediaDeletion{Generated: true}))(t); j != "j-1" {
		t.Errorf("DeleteTexts = %q", j)
	}
	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/texts/7", ""},
		{"POST", "/api/texts", `{"title":"T","date":"2026-03","organized":false,"tagIds":[1],"groupIds":[{"groupId":2,"videoIndex":0}]}`},
		{"PUT", "/api/texts/7", `{"title":"U","organized":false,"tagIds":[]}`},
		{"PUT", "/api/texts/7", `{"clearFields":["studioId"],"date":"","title":""}`},
		{"POST", "/api/texts/bulk", `{"clearFields":["details"],"code":"C","ids":[7,8],"tagIds":[3],"tagMode":"add"}`},
		{"POST", "/api/texts/find", `{"findFilter":{"page":2,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":{"groupsCriterion":{"value":[4],"modifier":"includes"},"organizedCriterion":{"value":true},"pathCriterion":{"value":"p","modifier":"includes"},"performersCriterion":{"value":[2],"modifier":"includes"},"studiosCriterion":{"value":[1],"modifier":"includes"},"tagsCriterion":{"value":[3],"modifier":"includes"},"titleCriterion":{"value":"t","modifier":"includes"}}}`},
		{"POST", "/api/texts/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"created_at","direction":"asc"},"objectFilter":{}}`},
		{"POST", "/api/texts/aggregate", ""},
		{"POST", "/api/texts/7/rescan", ""},
		{"POST", "/api/texts/from-file", `{"filePath":"/m/a"}`},
		{"DELETE", "/api/texts/7?deleteFile=true&deleteGenerated=false", ""},
		{"DELETE", "/api/texts/bulk", `{"deleteGenerated":true,"ids":[7,8]}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	n := len(*got)
	for i, err := range []error{
		func() error { _, err := c.UpdateText(ctx, 7, TextUpdate{Title: ptr(" ")}); return err }(),
		func() error { _, err := c.ClearTextFields(ctx, 7, "organized"); return err }(),
		second(c.BulkUpdateTexts(ctx, nil, TextBulkUpdate{})),
		second(c.BulkUpdateTexts(ctx, []int{7}, TextBulkUpdate{Clear: []TextField{TextFieldTitle}})),
		second(c.BulkUpdateTexts(ctx, []int{7}, TextBulkUpdate{Details: ptr("")})),
		func() error { _, err := c.CreateTextFromFile(ctx, " "); return err }(),
		func() error { _, err := c.DeleteTexts(ctx, nil, MediaDeletion{}); return err }(),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestTextLikes(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c, got := replier(t, 200, `3`)
	if n := must(c.AddLike(ctx, KindText, 7))(t); n != 3 {
		t.Errorf("AddLike = %d", n)
	}
	_ = must(c.AddLikeAt(ctx, KindText, 7, at))(t)
	noErr(t, c.RemoveLike(ctx, KindText, 7))
	noErr(t, c.RemoveLikeAt(ctx, KindText, 7, at))
	noErr(t, c.ResetLikes(ctx, KindText, 7))
	h, gotH := replier(t, 200, `{"playHistory":[],"likeHistory":["2026-01-02T03:04:05Z"]}`)
	if hist := must(h.History(ctx, KindText, 7))(t); len(hist.Likes) != 1 {
		t.Errorf("History = %+v", hist)
	}
	wantReq(t, *gotH, 0, "GET", "/api/texts/7/history", "")
	for i, w := range []struct{ method, path string }{
		{"POST", "/api/texts/7/like"},
		{"POST", "/api/texts/7/like/historical"},
		{"DELETE", "/api/texts/7/like"},
		{"DELETE", "/api/texts/7/like/history?at=2026-01-02T03%3A04%3A05Z"},
		{"POST", "/api/texts/7/like/reset"},
	} {
		wantReq(t, *got, i, w.method, w.path, "")
	}
}

func TestTextContent(t *testing.T) {
	c, got := replier(t, 200, `{"format":"txt","renderMode":"text","content":"hello"}`)
	if tc := must(c.TextContent(context.Background(), 7))(t); tc.Content != "hello" || tc.RenderMode != "text" {
		t.Errorf("TextContent = %+v", tc)
	}
	wantReq(t, *got, 0, "GET", "/api/texts/7/content", "")
}
