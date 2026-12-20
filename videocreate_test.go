package cove

import (
	"context"
	"testing"
)

func TestVideoCreateAndSetRequests(t *testing.T) {
	ctx := context.Background()
	at := 4.5
	c, got := replier(t, 200, `{"id":9,"jobId":"j-2","ids":[1,2],"count":2,"duration":14,"fileSize":486287,"verdict":"same"}`)
	cases := []struct {
		do           func() error
		method, path string
		body         string
	}{
		{func() error { _, err := c.CreateVideo(ctx, VideoCreate{Title: "T", TagIDs: []int{1}}); return err }, "POST", "/api/videos", `{"title":"T","organized":false,"tagIds":[1]}`},
		{func() error { _, err := c.CreateVideoFromFile(ctx, "/scratch/a.mp4"); return err }, "POST", "/api/videos/from-file", `{"filePath":"/scratch/a.mp4"}`},
		{func() error { _, err := c.DeleteVideos(ctx, []int{1, 2}, VideoDeletion{Files: true}); return err }, "POST", "/api/videos/destroy", `{"deleteFiles":true,"ids":[1,2]}`},
		{func() error { _, err := c.VideoTotals(ctx, VideoFilter{PathIncludes: "/m/"}); return err }, "POST", "/api/videos/aggregate",
			`{"findFilter":{"page":1,"perPage":1,"sort":"created_at","direction":"asc"},"objectFilter":{"pathCriterion":{"value":"/m/","modifier":"includes"}}}`},
		{func() error { _, err := c.FindVideoIDs(ctx, VideoFilter{}); return err }, "POST", "/api/videos/find-ids",
			`{"findFilter":{"page":1,"perPage":1000,"sort":"created_at","direction":"asc"},"objectFilter":{}}`},
		{func() error { _, err := c.CompareVideoCover(ctx, 9, "https://img.test/c.jpg"); return err }, "POST", "/api/videos/9/cover-comparison", `{"imageUrl":"https://img.test/c.jpg"}`},
		{func() error { return c.SetVideoCoverFromFrame(ctx, 9, &at) }, "POST", "/api/videos/9/cover/from-frame", `{"atSeconds":4.5}`},
		{func() error { return c.GenerateVideoScreenshot(ctx, 9, nil) }, "POST", "/api/videos/9/generate-screenshot", `{"atSeconds":null}`},
	}
	for i, tc := range cases {
		if err := tc.do(); err != nil {
			t.Errorf("%s %s: %v", tc.method, tc.path, err)
		}
		wantReq(t, *got, i, tc.method, tc.path, tc.body)
	}
	if tot, err := c.VideoTotals(ctx, VideoFilter{}); err != nil || tot.Count != 2 || tot.FileSize != 486287 {
		t.Errorf("VideoTotals = %+v, %v", tot, err)
	}
	if ids, err := c.FindVideoIDs(ctx, VideoFilter{}); err != nil || len(ids) != 2 {
		t.Errorf("FindVideoIDs = %v, %v", ids, err)
	}
	n := len(*got)
	if _, err := c.CreateVideoFromFile(ctx, " "); err == nil {
		t.Error("blank path accepted")
	}
	if _, err := c.DeleteVideos(ctx, nil, VideoDeletion{}); err == nil {
		t.Error("no ids accepted")
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}
