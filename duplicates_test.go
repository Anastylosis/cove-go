package cove

import (
	"context"
	"testing"
)

func TestDuplicateWorkflowRequests(t *testing.T) {
	ctx := context.Background()
	const sid = "6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b"
	c, got := replier(t, 200, `{"updatedGroupCount":3,"changedGroupCount":1,"queuedGroupCount":2,"jobId":"j-5"}`)
	noErr(t, c.SetDuplicateKeepers(ctx, sid, 4, DuplicateKeepers{VideoIDs: []int{10}}))
	noErr(t, c.SetDuplicateKeepers(ctx, sid, 4, DuplicateKeepers{VideoIDs: []int{10}, FileIDs: []int{20, 21}}))
	noErr(t, c.IgnoreDuplicateGroup(ctx, sid, 4))
	noErr(t, c.RestoreDuplicateGroup(ctx, sid, 4))
	ks, err := c.SelectDuplicateKeepers(ctx, sid, KeeperSelection{Rules: []KeeperRule{{Type: "path", Values: []string{"/keep/"}}, {Type: "resolution"}}, OverwriteManual: true})
	if err != nil || ks.Updated != 3 || ks.Changed != 1 {
		t.Errorf("SelectDuplicateKeepers = %+v, %v", ks, err)
	}
	q, err := c.ResolveDuplicates(ctx, sid, DuplicateResolution{GroupIDs: []int{4, 5}, Action: "merge", Metadata: &MergeMetadata{TagIDs: []int{}}, FileHandling: "attach"})
	if err != nil || q.Groups != 2 || q.JobID != "j-5" {
		t.Errorf("ResolveDuplicates = %+v, %v", q, err)
	}
	base := "/api/videos/duplicate-searches/" + sid
	wantReq(t, *got, 0, "PATCH", base+"/groups/4", `{"keepVideoIds":[10]}`)
	wantReq(t, *got, 1, "PATCH", base+"/groups/4", `{"keepFileIds":[20,21],"keepVideoIds":[10]}`)
	wantReq(t, *got, 2, "POST", base+"/groups/4/ignore", "")
	wantReq(t, *got, 3, "DELETE", base+"/groups/4/ignore", "")
	wantReq(t, *got, 4, "POST", base+"/auto-select", `{"rules":[{"type":"path","values":["/keep/"]},{"type":"resolution"}],"overwriteManual":true}`)
	wantReq(t, *got, 5, "POST", base+"/resolve", `{"action":"merge","deleteGenerated":true,"fileHandling":"attach","groupIds":[4,5],"metadata":{"tagIds":[]}}`)
	_, err = c.ResolveDuplicates(ctx, sid, DuplicateResolution{GroupIDs: []int{6}, KeepGenerated: true})
	noErr(t, err)
	wantReq(t, *got, 6, "POST", base+"/resolve", `{"deleteGenerated":false,"groupIds":[6]}`)

	l, gotL := replier(t, 200, `[{"id":"`+sid+`","matchType":"phash","distance":4,"status":"completed","groupCount":1,"videoCount":2,"unresolvedCount":1,"scoped":true,"createdAt":"2026-01-02T03:04:05Z"}]`)
	if ss := must(l.DuplicateSearches(ctx, 5))(t); len(ss) != 1 || !ss[0].Scoped {
		t.Errorf("DuplicateSearches = %+v", ss)
	}
	_, _ = l.DuplicateSearches(ctx, 0)
	wantReq(t, *gotL, 0, "GET", "/api/videos/duplicate-searches?limit=5", "")
	wantReq(t, *gotL, 1, "GET", "/api/videos/duplicate-searches", "")

	n := len(*got)
	for _, err := range []error{
		c.SetDuplicateKeepers(ctx, "", 1, DuplicateKeepers{VideoIDs: []int{1}}),
		func() error { _, err := c.SelectDuplicateKeepers(ctx, sid, KeeperSelection{}); return err }(),
		second(c.SelectDuplicateKeepers(ctx, sid, KeeperSelection{Rules: []KeeperRule{{Type: KeepResolution}}, GroupIDs: []int{}})),
		func() error {
			_, err := c.ResolveDuplicates(ctx, sid, DuplicateResolution{GroupIDs: []int{1}, Action: "keep"})
			return err
		}(),
		func() error { _, err := c.ResolveDuplicates(ctx, sid, DuplicateResolution{}); return err }(),
		func() error {
			_, err := c.ResolveDuplicates(ctx, sid, DuplicateResolution{GroupIDs: []int{1}, FileHandling: "attach"})
			return err
		}(),
		func() error {
			_, err := c.ResolveDuplicates(ctx, sid, DuplicateResolution{GroupIDs: []int{1}, Action: "merge", FileHandling: "attach", DeleteFiles: true})
			return err
		}(),
		func() error {
			_, err := c.ResolveDuplicates(ctx, sid, DuplicateResolution{GroupIDs: []int{1}, FileHandling: "keep"})
			return err
		}(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}
