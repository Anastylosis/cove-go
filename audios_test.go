package cove

import (
	"context"
	"testing"
	"time"
)

const audioJSON = `{"id":7,"title":"T","tagIds":[1],"imagePath":"/i?access_token=s","coverPath":"/c?access_token=s","groups":[{"id":2,"name":"G","videoIndex":1}],"files":[{"id":3,"path":"/m/a","basename":"a","size":9}],"createdAt":"2026-01-02T03:04:05Z","items":[{"id":7,"imagePath":"/i?access_token=s","coverPath":"/c?access_token=s"}],"totalCount":1,"ids":[7,8],"jobId":"j-1","count":2,"fileSize":18,"duration":3.5}`

func TestAudioRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, audioJSON)
	it := must(c.GetAudio(ctx, 7))(t)
	if it.ID != 7 || *it.Title != "T" || it.CreatedAt.IsZero() || it.Files[0].Path != "/m/a" || *it.ImagePath != "/i" || it.Groups[0].ID != 2 {
		t.Errorf("GetAudio = %+v", it)
	}
	_ = must(c.CreateAudio(ctx, AudioCreate{Title: "T", Date: "2026-03", TagIDs: []int{1}, Groups: []VideoGroupMember{{GroupID: 2}}}))(t)
	_ = must(c.UpdateAudio(ctx, 7, AudioUpdate{Title: ptr("U"), Organized: ptr(false), TagIDs: []int{}}))(t)
	_ = must(c.ClearAudioFields(ctx, 7, AudioFieldTitle, AudioFieldDate, AudioFieldStudio))(t)
	_ = must(c.BulkUpdateAudios(ctx, []int{7, 8}, AudioBulkUpdate{Code: ptr("C"), TagIDs: []int{3}, TagMode: BulkAdd, CustomFields: map[string]any{"k": 1}, CustomFieldMode: BulkSet, ClearCustomFields: []string{"old"}, Clear: []AudioField{AudioFieldDetails}}))(t)
	its, total, err := c.FindAudios(ctx, AudioFilter{PathIncludes: "p", TitleIncludes: "t", StudioIDs: []int{1}, PerformerIDs: []int{2}, TagIDs: []int{3}, GroupIDs: []int{4},
		Criteria: map[string]any{"organizedCriterion": map[string]any{"value": true}}}, ListOptions{Page: 2, PerPage: 10})
	if err != nil || total != 1 || len(its) != 1 || *its[0].ImagePath != "/i" {
		t.Errorf("FindAudios = %+v, %d, %v", its, total, err)
	}
	if all := must(c.FindAllAudios(ctx, AudioFilter{}))(t); len(all) != 1 {
		t.Errorf("FindAllAudios = %+v", all)
	}
	if tot := must(c.AudioTotals(ctx, AudioFilter{}))(t); tot.Count != 2 || tot.FileSize != 18 || tot.DurationSec != 3.5 {
		t.Errorf("AudioTotals = %+v", tot)
	}
	if j := must(c.RescanAudio(ctx, 7))(t); j != "j-1" {
		t.Errorf("RescanAudio = %q", j)
	}
	if j := must(c.CreateAudioFromFile(ctx, "/m/a"))(t); j.ID != 7 {
		t.Errorf("CreateAudioFromFile = %+v", j)
	}
	noErr(t, c.DeleteAudio(ctx, 7, MediaDeletion{Files: true}))
	if j := must(c.DeleteAudios(ctx, []int{7, 8}, MediaDeletion{Generated: true}))(t); j != "j-1" {
		t.Errorf("DeleteAudios = %q", j)
	}
	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/audios/7", ""},
		{"POST", "/api/audios", `{"title":"T","date":"2026-03","organized":false,"tagIds":[1],"groupIds":[{"groupId":2,"videoIndex":0}]}`},
		{"PUT", "/api/audios/7", `{"title":"U","organized":false,"tagIds":[]}`},
		{"PUT", "/api/audios/7", `{"clearFields":["studioId"],"date":"","title":""}`},
		{"POST", "/api/audios/bulk", `{"clearFields":["details","customFields.old"],"code":"C","customFieldMode":"set","customFields":{"k":1},"ids":[7,8],"tagIds":[3],"tagMode":"add"}`},
		{"POST", "/api/audios/find", `{"findFilter":{"page":2,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":{"groupsCriterion":{"value":[4],"modifier":"includes"},"organizedCriterion":{"value":true},"pathCriterion":{"value":"p","modifier":"includes"},"performersCriterion":{"value":[2],"modifier":"includes"},"studiosCriterion":{"value":[1],"modifier":"includes"},"tagsCriterion":{"value":[3],"modifier":"includes"},"titleCriterion":{"value":"t","modifier":"includes"}}}`},
		{"POST", "/api/audios/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"created_at","direction":"asc"},"objectFilter":{}}`},
		{"POST", "/api/audios/aggregate", ""},
		{"POST", "/api/audios/7/rescan", ""},
		{"POST", "/api/audios/from-file", `{"filePath":"/m/a"}`},
		{"DELETE", "/api/audios/7?deleteFile=true&deleteGenerated=false", ""},
		{"DELETE", "/api/audios/bulk", `{"deleteGenerated":true,"ids":[7,8]}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	n := len(*got)
	for i, err := range []error{
		func() error { _, err := c.UpdateAudio(ctx, 7, AudioUpdate{Title: ptr(" ")}); return err }(),
		func() error { _, err := c.ClearAudioFields(ctx, 7, "organized"); return err }(),
		second(c.BulkUpdateAudios(ctx, nil, AudioBulkUpdate{})),
		second(c.BulkUpdateAudios(ctx, []int{7}, AudioBulkUpdate{Clear: []AudioField{AudioFieldTitle}})),
		second(c.BulkUpdateAudios(ctx, []int{7}, AudioBulkUpdate{Details: ptr("")})),
		func() error { _, err := c.CreateAudioFromFile(ctx, " "); return err }(),
		func() error { _, err := c.DeleteAudios(ctx, nil, MediaDeletion{}); return err }(),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestAudioLikes(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c, got := replier(t, 200, `3`)
	if n := must(c.AddLike(ctx, KindAudio, 7))(t); n != 3 {
		t.Errorf("AddLike = %d", n)
	}
	_ = must(c.AddLikeAt(ctx, KindAudio, 7, at))(t)
	noErr(t, c.RemoveLike(ctx, KindAudio, 7))
	noErr(t, c.RemoveLikeAt(ctx, KindAudio, 7, at))
	noErr(t, c.ResetLikes(ctx, KindAudio, 7))
	noErr(t, c.ResetActivity(ctx, KindAudio, 7))
	h, gotH := replier(t, 200, `{"playHistory":[],"likeHistory":["2026-01-02T03:04:05Z"]}`)
	if hist := must(h.History(ctx, KindAudio, 7))(t); len(hist.Likes) != 1 {
		t.Errorf("History = %+v", hist)
	}
	wantReq(t, *gotH, 0, "GET", "/api/audios/7/history", "")
	for i, w := range []struct{ method, path string }{
		{"POST", "/api/audios/7/like"},
		{"POST", "/api/audios/7/like/historical"},
		{"DELETE", "/api/audios/7/like"},
		{"DELETE", "/api/audios/7/like/history?at=2026-01-02T03%3A04%3A05Z"},
		{"POST", "/api/audios/7/like/reset"},
		{"POST", "/api/audios/7/activity/reset"},
	} {
		wantReq(t, *got, i, w.method, w.path, "")
	}
}
