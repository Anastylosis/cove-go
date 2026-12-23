package cove

import (
	"context"
	"testing"
)

func TestBulkRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":1,"name":"N","jobId":"j-9","itemCount":2}`)
	desc, yes, r := "d", true, 70
	cases := []struct {
		do           func() error
		method, path string
		body         string
	}{
		{func() error {
			return second(c.BulkUpdateTags(ctx, []int{1, 2}, TagBulkUpdate{Description: &desc, ParentIDs: []int{5}, ParentMode: BulkAdd, Clear: []TagField{TagFieldTagGroup}}))
		}, "POST", "/api/tags/bulk", `{"clearFields":["tagGroupId"],"description":"d","ids":[1,2],"parentIds":[5],"parentMode":"add"}`},
		{func() error {
			return second(c.BulkUpdatePerformers(ctx, []int{3}, PerformerBulkUpdate{Favorite: &yes, TagIDs: []int{}, Clear: []PerformerField{PerformerFieldCountry}, ClearCustomFields: []string{"eyes"}}))
		}, "POST", "/api/performers/bulk", `{"clearFields":["country","customFields.eyes"],"favorite":true,"ids":[3],"tagIds":[]}`},
		{func() error {
			return second(c.BulkUpdateStudios(ctx, []int{4}, StudioBulkUpdate{Rating: &r, TagIDs: []int{6}, TagMode: BulkRemove}))
		}, "POST", "/api/studios/bulk", `{"ids":[4],"rating":70,"tagIds":[6],"tagMode":"remove"}`},
		{func() error { _, err := c.DeleteTags(ctx, []int{1, 2}); return err }, "DELETE", "/api/tags/bulk", `{"ids":[1,2]}`},
		{func() error { _, err := c.DeletePerformers(ctx, []int{3}); return err }, "DELETE", "/api/performers/bulk", `{"ids":[3]}`},
		{func() error { _, err := c.DeleteStudios(ctx, []int{4}); return err }, "DELETE", "/api/studios/bulk", `{"ids":[4]}`},
		{func() error { _, err := c.MergeTags(ctx, 1, []int{2}); return err }, "POST", "/api/tags/merge", `{"sourceIds":[2],"targetId":1}`},
		{func() error { _, err := c.MergePerformers(ctx, 1, []int{2, 3}); return err }, "POST", "/api/performers/merge", `{"sourceIds":[2,3],"targetId":1}`},
		{func() error { _, err := c.MergeStudios(ctx, 1, []int{2}); return err }, "POST", "/api/studios/merge", `{"sourceIds":[2],"targetId":1}`},
		{func() error { _, err := c.AddTagAlias(ctx, 1, "alt"); return err }, "POST", "/api/tags/1/aliases", `{"alias":"alt"}`},
		{func() error { _, err := c.AddStudioAlias(ctx, 4, "alt"); return err }, "POST", "/api/studios/4/aliases", `{"alias":"alt"}`},
	}
	for i, tc := range cases {
		if err := tc.do(); err != nil {
			t.Errorf("%s %s: %v", tc.method, tc.path, err)
		}
		wantReq(t, *got, i, tc.method, tc.path, tc.body)
	}
	if id, err := c.DeleteTags(ctx, []int{1}); err != nil || id != "j-9" {
		t.Errorf("DeleteTags = %q, %v", id, err)
	}

	n := len(*got)
	blank := ""
	for _, err := range []error{
		second(c.BulkUpdateTags(ctx, nil, TagBulkUpdate{})),
		second(c.BulkUpdateTags(ctx, []int{1}, TagBulkUpdate{Clear: []TagField{TagFieldDescription}})),
		second(c.BulkUpdatePerformers(ctx, []int{1}, PerformerBulkUpdate{Details: &blank})),
		second(c.BulkUpdatePerformers(ctx, []int{1}, PerformerBulkUpdate{Gender: ptr(Gender("NON_BINARY"))})),
		second(c.BulkUpdatePerformers(ctx, []int{1}, PerformerBulkUpdate{Country: ptr("XX"), Clear: []PerformerField{PerformerFieldCountry}})),
		second(c.BulkUpdateVideos(ctx, []int{1}, VideoBulkUpdate{CustomFields: map[string]any{"a": 1}, ClearCustomFields: []string{"a"}})),
		second(c.CreatePerformer(ctx, PerformerCreate{Name: "a", Gender: "3"})),
		second(c.CreatePerformer(ctx, PerformerCreate{Name: "a", Circumcised: "yes"})),
		second(c.UpdatePerformer(ctx, 1, PerformerUpdate{Gender: ptr(Gender("TRANSGENDER_FEMALE"))})),
		second(c.UpdatePerformer(ctx, 1, PerformerUpdate{Circumcised: ptr(Circumcised("yes"))})),
		second(c.BulkUpdateStudios(ctx, []int{1}, StudioBulkUpdate{Clear: []StudioField{"name"}})),
		func() error { _, err := c.DeleteStudios(ctx, nil); return err }(),
		func() error { _, err := c.MergeTags(ctx, 1, nil); return err }(),
		func() error { _, err := c.AddTagAlias(ctx, 1, " "); return err }(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Errorf("refused calls sent %d requests", len(*got)-n)
	}
}

func TestBulkUpdateVideos(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"updated":2}`)
	n, err := c.BulkUpdateVideos(ctx, []int{7, 8}, VideoBulkUpdate{Code: ptr("C"), Organized: ptr(false), Rating: ptr(80),
		TagIDs: []int{3}, TagMode: BulkAdd, Groups: []VideoGroupMember{{GroupID: 4, Index: 1}}, GroupMode: BulkAdd,
		Clear: []VideoField{FieldStudio}, ClearCustomFields: []string{"old"}})
	if err != nil || n != 2 {
		t.Errorf("BulkUpdateVideos = %d, %v", n, err)
	}
	wantReqs(t, *got, []reqCase{{"POST", "/api/videos/bulk", `{"clearFields":["studioId","customFields.old"],"code":"C","groupIds":[{"groupId":4,"videoIndex":1}],"groupMode":"add","ids":[7,8],"organized":false,"rating":80,"tagIds":[3],"tagMode":"add"}`}})
	for name, err := range map[string]error{
		"no ids":        second(c.BulkUpdateVideos(ctx, nil, VideoBulkUpdate{})),
		"blank date":    second(c.BulkUpdateVideos(ctx, []int{7}, VideoBulkUpdate{Date: ptr(" ")})),
		"cleared title": second(c.BulkUpdateVideos(ctx, []int{7}, VideoBulkUpdate{Clear: []VideoField{FieldTitle}})),
	} {
		if err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}
