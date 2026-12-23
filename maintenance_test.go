package cove

import (
	"context"
	"testing"
)

func TestMaintenanceRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"jobId":"j-7","path":"/backups/b.sql","backupPath":"/backups/c.json","sizeBytes":5,"timestamp":"t","caseSensitive":true,"updated":2,"thumbnails":{"missing":3,"total":9}}`)
	cases := []struct {
		do           func() error
		method, path string
		body         string
	}{
		{func() error { return c.CancelJob(ctx, "j 1") }, "DELETE", "/api/jobs/j%201", ""},
		{func() error { return c.MoveJob(ctx, "j1", "j0") }, "PUT", "/api/jobs/j1/reorder", `{"beforeJobId":"j0"}`},
		{func() error { return c.MoveJob(ctx, "j1", "") }, "PUT", "/api/jobs/j1/reorder", `{"beforeJobId":null}`},
		{func() error { _, err := c.StartBackup(ctx); return err }, "POST", "/api/jobs/backup", ""},
		{func() error { _, err := c.LatestBackup(ctx); return err }, "GET", "/api/jobs/backup/latest", ""},
		{func() error { _, err := c.BackupConfig(ctx); return err }, "POST", "/api/database/config/backup", ""},
		{func() error { _, err := c.LatestConfigBackup(ctx); return err }, "GET", "/api/database/config/latest-backup", ""},
		{func() error { _, err := c.StartOptimize(ctx); return err }, "POST", "/api/database/optimize", ""},
		{func() error { _, err := c.StartGenerateThumbnails(ctx); return err }, "POST", "/api/jobs/generate-thumbnails", ""},
		{func() error { _, err := c.StartMissingImagePhashes(ctx); return err }, "POST", "/api/jobs/generate-image-phashes", ""},
		{func() error {
			_, err := c.StartClean(ctx, CleanOptions{Paths: []string{"/media"}, DryRun: true})
			return err
		}, "POST", "/api/metadata/clean", `{"paths":["/media"],"dryRun":true}`},
		{func() error { _, err := c.StartClean(ctx, CleanOptions{WholeLibrary: true}); return err }, "POST", "/api/metadata/clean", `{}`},
		{func() error { _, err := c.StartCleanGenerated(ctx); return err }, "POST", "/api/metadata/clean-generated", ""},
		{func() error { _, err := c.StartExport(ctx, ExportOptions{SkipGroups: true}); return err }, "POST", "/api/metadata/export",
			`{"includeGalleries":true,"includeGroups":false,"includePerformers":true,"includeStudios":true,"includeTags":true,"includeVideos":true}`},
		{func() error {
			_, err := c.StartImport(ctx, ImportOptions{Path: "/backups/e.json", Overwrite: true})
			return err
		}, "POST", "/api/metadata/import", `{"duplicateHandling":true,"filePath":"/backups/e.json"}`},
		{func() error { _, err := c.StartFingerprintSync(ctx, "http://other.test/graphql", ""); return err }, "POST", "/api/metadata/sync-fingerprints", `{"apiKey":null,"sourceUrl":"http://other.test/graphql"}`},
		{func() error {
			_, err := c.EstimateGenerate(ctx, GenerateOptions{VideoIDs: []int{1}, Previews: true})
			return err
		}, "POST", "/api/metadata/generate/estimate",
			`{"videoIds":[1],"thumbnails":false,"previews":true,"sprites":false,"vrStereo":false,"segmentCovers":false,"phashes":false,"md5":false,"imageThumbnails":false,"imagePhashes":false,"galleryThumbnails":false,"audioPhashes":false,"textPhashes":false,"overwrite":false}`},
		{func() error { _, err := c.PathsCaseSensitive(ctx); return err }, "GET", "/api/metadata/filesystem-policy", ""},
		{func() error {
			_, err := c.SetFingerprints(ctx, 4, []Fingerprint{{Type: "oshash", Value: "ab"}, {Type: "md5", Value: "cd"}})
			return err
		}, "POST", "/api/files/fingerprints", `{"fileId":4,"fingerprints":[{"type":"oshash","value":"ab"},{"type":"md5","value":"cd"}]}`},
	}
	for i, tc := range cases {
		if err := tc.do(); err != nil {
			t.Errorf("%s %s: %v", tc.method, tc.path, err)
		}
		wantReq(t, *got, i, tc.method, tc.path, tc.body)
	}
	if p := must(c.LatestBackup(ctx))(t); p != "/backups/b.sql" {
		t.Errorf("LatestBackup = %q", p)
	}
	if e := must(c.EstimateGenerate(ctx, GenerateOptions{}))(t); e.Thumbnails == nil || e.Thumbnails.Missing != 3 || e.Previews != nil {
		t.Errorf("EstimateGenerate = %+v", e)
	}
	n := len(*got)
	if _, err := c.StartImport(ctx, ImportOptions{Path: " "}); err == nil {
		t.Error("blank import path accepted")
	}
	if _, err := c.SetFingerprints(ctx, 4, nil); err == nil {
		t.Error("no fingerprints accepted")
	}
	if _, err := c.StartGenerate(ctx, GenerateOptions{Thumbnails: true}); err == nil {
		t.Error("unscoped generate accepted")
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}

	l, gotL := replier(t, 200, `[{"id":"j1","type":"scan","status":"completed","startedAt":"2026-01-02T03:04:05Z","canRetry":true}]`)
	if js := must(l.Jobs(ctx))(t); len(js) != 1 || js[0].StartedAt == nil {
		t.Errorf("Jobs = %+v", js)
	}
	if h := must(l.JobHistory(ctx))(t); !h[0].CanRetry {
		t.Errorf("JobHistory = %+v", h)
	}
	wantReq(t, *gotL, 0, "GET", "/api/jobs", "")
	wantReq(t, *gotL, 1, "GET", "/api/jobs/history", "")
}

func TestRetryJob(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"method":"POST","path":"/api/metadata/scan","body":"{\"paths\":[\"/media\"]}","jobId":"j-new"}`)
	id, err := c.RetryJob(ctx, "j-old")
	if err != nil || id != "j-new" {
		t.Errorf("RetryJob = %q, %v", id, err)
	}
	wantReq(t, *got, 0, "GET", "/api/jobs/j-old/retry-request", "")
	wantReq(t, *got, 1, "POST", "/api/metadata/scan", `{"paths":["/media"]}`)

	bad, _ := replier(t, 200, `{"method":"GET","path":"https://elsewhere.test/x","body":null}`)
	if _, err := bad.RetryJob(ctx, "j"); err == nil {
		t.Error("a request outside the API was replayed")
	}
}
