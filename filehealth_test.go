package cove

import (
	"context"
	"testing"
)

func TestFileHealthRequests(t *testing.T) {
	ctx := context.Background()
	const run = "6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b"
	c, got := replier(t, 200, `{"id":"`+run+`","runId":"`+run+`","jobId":"j-1","status":"completed","open":2,"queued":1,"markdown":"# R",
"checks":[{"id":"missing-files","checkId":"missing-files","enabled":true,"openByCode":{"gone":2},"coverage":{"checked":1,"total":2,"kinds":[{"kind":"video","probePace":{"secondsPerFile":0.5,"files":3}}]}}],"fixes":[{"id":"ignore","destructive":false}]}`)
	checks, fixes, err := c.FileHealthChecks(ctx)
	if err != nil || len(checks) != 1 || len(fixes) != 1 {
		t.Errorf("FileHealthChecks = %v, %v, %v", checks, fixes, err)
	}
	if s := must(c.FileHealthSettings(ctx))(t); len(s) != 1 || !s[0].Enabled {
		t.Errorf("FileHealthSettings = %+v", s)
	}
	_ = must(c.UpdateFileHealthSettings(ctx, FileHealthSettingUpdate{CheckID: "missing-files", Enabled: ptr(false)}))(t)
	st, err := c.StartFileHealth(ctx, FileHealthOptions{CheckIDs: []string{"missing-files"}, Paths: []string{"/m"}})
	if err != nil || st.RunID != run || st.JobID != "j-1" {
		t.Errorf("StartFileHealth = %+v, %v", st, err)
	}
	if x := must(c.GetFileHealthRun(ctx, run))(t); x.Status != "completed" {
		t.Errorf("GetFileHealthRun = %+v", x)
	}
	noErr(t, c.DeleteFileHealthRun(ctx, run))
	if s := must(c.FileHealthSummary(ctx))(t); s.Open != 2 || s.Checks[0].OpenByCode["gone"] != 2 || s.Checks[0].Coverage.Kinds[0].ProbePace.Files != 3 {
		t.Errorf("FileHealthSummary = %+v", s)
	}
	if d := must(c.DiagnoseFileHealthIssue(ctx, 5, true))(t); d.Markdown != "# R" {
		t.Errorf("DiagnoseFileHealthIssue = %+v", d)
	}
	noErr(t, c.IgnoreFileHealthIssue(ctx, 5))
	noErr(t, c.RestoreFileHealthIssue(ctx, 5))
	_ = must(c.RelinkFileHealthIssue(ctx, 5, "/m/b"))(t)
	if x := must(c.FixFileHealthIssues(ctx, FixReprobe, 5, 6))(t); x.Queued != 1 || *x.JobID != "j-1" {
		t.Errorf("FixFileHealthIssues = %+v", x)
	}
	_ = must(c.FixFileHealthIssues(ctx, FixRemoveRecord, 5))(t)
	_ = must(c.FixAllFileHealthIssues(ctx, FixRemoveRecord, FileHealthFilter{Code: "gone", EntityID: 3}))(t)
	_ = must(c.FixAllFileHealthIssues(ctx, FixReprobe, FileHealthFilter{}))(t)
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/file-health/checks", ""},
		{"GET", "/api/file-health/settings", ""},
		{"PUT", "/api/file-health/settings", `{"checks":[{"checkId":"missing-files","enabled":false}]}`},
		{"POST", "/api/file-health/runs", `{"checkIds":["missing-files"],"includePaths":["/m"]}`},
		{"GET", "/api/file-health/runs/" + run, ""},
		{"DELETE", "/api/file-health/runs/" + run, ""},
		{"GET", "/api/file-health/issues/summary", ""},
		{"GET", "/api/file-health/issues/5/diagnostics?includeNames=true", ""},
		{"POST", "/api/file-health/issues/5/ignore", ""},
		{"DELETE", "/api/file-health/issues/5/ignore", ""},
		{"POST", "/api/file-health/issues/5/relink", `{"newPath":"/m/b"}`},
		{"POST", "/api/file-health/fixes/re-probe", `{"issueIds":[5,6]}`},
		{"POST", "/api/file-health/fixes/remove-record", `{"issueIds":[5]}`},
		{"POST", "/api/file-health/fixes/remove-record", `{"all":true,"filter":{"code":"gone","entityId":3}}`},
		{"POST", "/api/file-health/fixes/re-probe", `{"all":true,"filter":{}}`},
	})
	n := len(*got)
	for i, err := range []error{
		second(c.UpdateFileHealthSettings(ctx)),
		second(c.RelinkFileHealthIssue(ctx, 5, "")),
		second(c.FixFileHealthIssues(ctx, FixReprobe)),
		second(c.FixFileHealthIssues(ctx, "", 5)),
		second(c.FixAllFileHealthIssues(ctx, FixRemoveRecord, FileHealthFilter{})),
		second(c.FixAllFileHealthIssues(ctx, "Remove-Record", FileHealthFilter{})),
		second(c.FixAllFileHealthIssues(ctx, FixRemoveRecord, FileHealthFilter{Status: IssueOpen, IncludeDisabled: true})),
		second(c.FixAllFileHealthIssues(ctx, FixRemoveRecord, FileHealthFilter{CheckID: " ", Fixable: ptr(true)})),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}

	l, gotL := replier(t, 200, `[{"id":5,"code":"gone"}]`)
	if is := must(l.EntityFileHealth(ctx, KindVideo, 3))(t); is[0].Code != "gone" {
		t.Errorf("EntityFileHealth = %+v", is)
	}
	m, gotM := replier(t, 200, `[{"id":"`+run+`"}]`)
	_ = must(m.FileHealthRuns(ctx, 5))(t)
	p, gotP := replier(t, 200, `{"items":[{"id":5,"lastFix":{"fixId":"re-probe","status":"failed"}}],"totalCount":1}`)
	is, total, err := p.FileHealthIssues(ctx, FileHealthFilter{CheckID: "c", Status: IssueIgnored, Code: "gone", EntityKind: "video", EntityID: 3, Query: "a", Fixable: ptr(true), FixID: "f", FixFailed: ptr(false), IncludeDisabled: true}, ListOptions{Sort: "path", Page: 2, PerPage: 10})
	if err != nil || total != 1 || is[0].LastFix.Status != "failed" {
		t.Errorf("FileHealthIssues = %+v, %d, %v", is, total, err)
	}
	wantReqs(t, *gotL, []reqCase{{"GET", "/api/file-health/entities/video/3/issues", ""}})
	wantReqs(t, *gotM, []reqCase{{"GET", "/api/file-health/runs?limit=5", ""}})
	wantReqs(t, *gotP, []reqCase{{"GET", "/api/file-health/issues?checkId=c&code=gone&entityId=3&entityKind=video&fixFailed=false&fixId=f&fixable=true&includeDisabled=true&page=2&perPage=10&q=a&sort=path&status=ignored", ""}})
}
