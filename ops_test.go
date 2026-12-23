package cove

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// replier answers every request with status and body, and records them.
func replier(t *testing.T, status int, body string) (*Client, *[]recorded) {
	var got []recorded
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, recorded{r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type"), b})
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	return c, &got
}

// seedRE is the random part of a video find; see findVideoPage.
var seedRE = regexp.MustCompile(`,"seed":[1-9][0-9]*`)

func wantReq(t *testing.T, got []recorded, i int, method, path, body string) {
	t.Helper()
	if len(got) <= i {
		t.Fatalf("only %d requests, want request %d", len(got), i)
	}
	r := got[i]
	p := r.path
	if method == http.MethodGet { // drop the cache-busting nonce
		p, _, _ = strings.Cut(p, "_cg=")
		p = strings.TrimRight(p, "?&")
	}
	sent := string(r.body)
	if !strings.Contains(sent, `"sort":"random"`) {
		sent = seedRE.ReplaceAllString(sent, "")
	}
	if r.method != method || p != path || (body != "" && sent != body) {
		t.Errorf("request %d = %s %s %s\nwant      %s %s %s", i, r.method, p, sent, method, path, body)
	}
}

func TestVideoFilesDecode(t *testing.T) {
	c, _ := replier(t, 200, `{"id":2,"primaryFileId":7,"remoteIds":[{"endpoint":"https://s/graphql","remoteId":"abc"}],
"files":[{"id":5,"path":"/m/a.mp4","basename":"a.mp4","format":"mp4","width":1920,"height":1080,"duration":61.5,
"videoCodec":"h264","audioCodec":"aac","frameRate":29.97,"bitRate":4000000,"size":123,
"fingerprints":[{"type":"phash","value":"8aba"}],"captions":[{"id":1,"languageCode":"en","captionType":"srt","filename":"a.en.srt"}],"sourceUnreadableReason":null},
{"id":7,"path":"/m/b.mp4"}]}`)
	v, err := c.GetVideo(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	f := v.Files[0]
	if *v.PrimaryFileID != 7 || v.PrimaryFile().ID != 7 || len(v.RemoteIDs) != 1 || v.RemoteIDs[0].RemoteID != "abc" {
		t.Errorf("video = %+v", v)
	}
	if f.Format != "mp4" || f.VideoCodec != "h264" || f.AudioCodec != "aac" || f.FrameRate != 29.97 || f.BitRate != 4000000 ||
		f.Duration != 61.5 || f.Fingerprint("phash") != "8aba" || f.Captions[0].LanguageCode != "en" || f.Captions[0].Filename != "a.en.srt" {
		t.Errorf("file = %+v", f)
	}
}

func TestUpdatedAfterFilter(t *testing.T) {
	c, got := replier(t, 200, `{"totalCount":0,"items":[]}`)
	at := time.Date(2026, 12, 17, 18, 40, 0, 0, time.FixedZone("x", 3600))
	if _, _, err := c.FindVideos(context.Background(), VideoFilter{UpdatedAfter: at}, ListOptions{PerPage: 10}); err != nil {
		t.Fatal(err)
	}
	if b := string((*got)[0].body); !strings.Contains(b, `"updatedAtCriterion":{"value":"2026-12-17T17:40:00Z","modifier":"greaterThan"}`) {
		t.Errorf("body = %s", b)
	}
}

func TestMoveFiles(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"moved":2,"total":2}`)
	r, err := c.MoveFiles(ctx, []int{3, 4}, "/media/x")
	if err != nil || r.Moved != 2 || r.Total != 2 {
		t.Fatal(r, err)
	}
	wantReq(t, *got, 0, "POST", "/api/files/move", `{"destinationPath":"/media/x","fileIds":[3,4]}`)

	// A name conflict is a 200 that moved nothing.
	c, _ = replier(t, 200, `{"moved":0,"total":1}`)
	r, err = c.MoveFiles(ctx, []int{3}, "/media/x")
	if !errors.Is(err, ErrIncomplete) || r.Moved != 0 {
		t.Errorf("conflict = %+v, %v; want ErrIncomplete", r, err)
	}

	c, _ = replier(t, 400, `Destination directory does not exist`)
	_, err = c.MoveFiles(ctx, []int{3}, "/media/none")
	var he *HTTPError
	if !errors.As(err, &he) || he.StatusCode != 400 || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing destination = %v", err)
	}

	c, got = replier(t, 200, `{}`)
	if _, err := c.MoveFiles(ctx, nil, "/m"); err == nil {
		t.Error("no ids accepted")
	}
	if _, err := c.MoveFiles(ctx, []int{1}, " "); err == nil {
		t.Error("blank destination accepted")
	}
	if len(*got) != 0 {
		t.Errorf("sent %d requests", len(*got))
	}
}

func TestDeleteFiles(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"deleted":2}`)
	if n, err := c.DeleteFiles(ctx, []int{3, 4}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	wantReq(t, *got, 0, "POST", "/api/files/delete", `{"deleteFromDisk":true,"fileIds":[3,4]}`)

	c, _ = replier(t, 200, `{"deleted":1}`)
	if n, err := c.DeleteFiles(ctx, []int{3, 4}); !errors.Is(err, ErrIncomplete) || n != 1 {
		t.Errorf("short delete = %d, %v", n, err)
	}
	c, _ = replier(t, 409, `Set another file as primary before deleting the current primary file`)
	if _, err := c.DeleteFiles(ctx, []int{3}); !errors.Is(err, ErrConflict) {
		t.Errorf("primary delete = %v, want ErrConflict", err)
	}
	if _, err := c.DeleteFiles(ctx, nil); err == nil {
		t.Error("no ids accepted")
	}
}

func TestFindTexts(t *testing.T) {
	c, got := replier(t, 200, `{"totalCount":2,"items":[
{"id":1,"files":[{"id":10,"path":"/m/a.en.srt","basename":"a.en.srt","format":"srt","size":9,"wordCount":3}]},
{"id":2,"files":[{"id":11,"path":"/m/a.en.srt.bak"}]}]}`)
	ts, err := c.FindTextsByPath(context.Background(), "/m/a.en.srt")
	if err != nil || len(ts) != 2 || ts[0].Files[0].ID != 10 || *ts[0].Files[0].WordCount != 3 {
		t.Fatal(ts, err)
	}
	if b := string((*got)[0].body); !strings.Contains(b, `"pathCriterion":{"value":"/m/a.en.srt","modifier":"includes"}`) {
		t.Errorf("body = %s", b)
	}
	tx, err := c.FindTextByPath(context.Background(), "/m/a.en.srt")
	if err != nil || tx.ID != 1 {
		t.Errorf("exact = %+v, %v", tx, err)
	}
	if _, err := c.FindTextByPath(context.Background(), "/m/other.srt"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing = %v, want ErrNotFound", err)
	}
	if _, err := c.FindTextsByPath(context.Background(), ""); err == nil {
		t.Error("blank path accepted")
	}
}

func TestDeleteVideo(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 204, ``)
	if err := c.DeleteVideo(ctx, 5, VideoDeletion{Files: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteVideo(ctx, 5, VideoDeletion{Generated: true}); err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "DELETE", "/api/videos/5?deleteFile=true&deleteGenerated=false", "")
	wantReq(t, *got, 1, "DELETE", "/api/videos/5?deleteFile=false&deleteGenerated=true", "")
	c, _ = replier(t, 404, `{"title":"Not Found"}`)
	if err := c.DeleteVideo(ctx, 5, VideoDeletion{Files: true}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing = %v", err)
	}
}

func TestMergeVideos(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":2,"imagePath":"/i?access_token=tok-secret","files":[{"id":1},{"id":2}]}`)
	v, err := c.MergeVideos(ctx, 2, []int{3, 4}, MergeOptions{})
	if err != nil || len(v.Files) != 2 || strings.Contains(*v.ImagePath, "access_token") {
		t.Fatal(v, err)
	}
	_, err = c.MergeVideos(ctx, 2, []int{3}, MergeOptions{
		FileHandling: MergeRemove, DeleteFiles: true, KeepGenerated: true,
		Metadata: &MergeMetadata{Fields: map[string]string{"title": "source"}, TagIDs: []int{9}, RemoteIDs: []RemoteID{{"https://s/graphql", "x"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/merge", `{"targetId":2,"sourceIds":[3,4],"fileHandling":{"mode":"attach","deleteFiles":false,"deleteGenerated":true}}`)
	wantReq(t, *got, 1, "POST", "/api/videos/merge",
		`{"targetId":2,"sourceIds":[3],"metadata":{"fields":{"title":"source"},"tagIds":[9],"remoteIds":[{"endpoint":"https://s/graphql","remoteId":"x"}]},"fileHandling":{"mode":"remove","deleteFiles":true,"deleteGenerated":false}}`)

	n := len(*got)
	for name, call := range map[string]func() error{
		"no sources":        func() error { _, e := c.MergeVideos(ctx, 2, nil, MergeOptions{}); return e },
		"into itself":       func() error { _, e := c.MergeVideos(ctx, 2, []int{2}, MergeOptions{}); return e },
		"unknown mode":      func() error { _, e := c.MergeVideos(ctx, 2, []int{3}, MergeOptions{FileHandling: "x"}); return e },
		"delete with keep":  func() error { _, e := c.MergeVideos(ctx, 2, []int{3}, MergeOptions{DeleteFiles: true}); return e },
		"assess no sources": func() error { _, e := c.AssessMerge(ctx, 2, nil); return e },
	} {
		if call() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if len(*got) != n {
		t.Errorf("refused calls still sent %d requests", len(*got)-n)
	}

	c, _ = replier(t, 404, `{"title":"Not Found"}`)
	if _, err := c.MergeVideos(ctx, 2, []int{3}, MergeOptions{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing = %v", err)
	}
}

func TestAssessMerge(t *testing.T) {
	c, got := replier(t, 200, `[{"videoId":3,"filesEquivalent":true,"timelineItemCount":0}]`)
	as, err := c.AssessMerge(context.Background(), 2, []int{3})
	if err != nil || len(as) != 1 || !as[0].FilesEquivalent || as[0].VideoID != 3 {
		t.Fatal(as, err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/merge/assess", `{"sourceIds":[3],"targetId":2}`)
}

func TestSetPrimaryFile(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"primaryFileId":7,"mapped":0,"deleted":0}`)
	if err := c.SetPrimaryFile(ctx, 2, 7, 5); err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/2/alignments/apply", `{"expectedPrimaryFileId":5,"fileId":7,"resolution":"direct"}`)
	if err := c.SetPrimaryFile(ctx, 2, 7, 0); err == nil {
		t.Error("missing expected primary accepted")
	}
	c, _ = replier(t, 200, `{"primaryFileId":5}`)
	if err := c.SetPrimaryFile(ctx, 2, 7, 5); err == nil {
		t.Error("a primary that did not change was accepted")
	}
	c, _ = replier(t, 409, `primary changed`)
	if err := c.SetPrimaryFile(ctx, 2, 7, 5); !errors.Is(err, ErrConflict) {
		t.Errorf("stale primary = %v, want ErrConflict", err)
	}
}

func TestSplitAssignRescan(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"videoId":6}`)
	if id, err := c.SplitFile(ctx, 2, 7, SplitOptions{}); err != nil || id != 6 {
		t.Fatal(id, err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/2/split-file", `{"fileId":7}`)

	c, got = replier(t, 200, `{}`)
	if err := c.AssignFile(ctx, 2, 7); err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/2/assign-file", `{"fileId":7}`)
	c, _ = replier(t, 409, `Set another file as primary before moving this file`)
	if err := c.AssignFile(ctx, 2, 7); !errors.Is(err, ErrConflict) {
		t.Errorf("assign = %v, want ErrConflict", err)
	}

	c, got = replier(t, 200, `{"jobId":"j1"}`)
	if id, err := c.RescanVideo(ctx, 2); err != nil || id != "j1" {
		t.Fatal(id, err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/2/rescan", "")
}

func TestVideoUpdateLists(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":2,"remoteIds":[{"endpoint":"e","remoteId":"x"}]}`)
	v, err := c.UpdateVideo(ctx, 2, VideoUpdate{RemoteIDs: []RemoteID{{"e", "x"}}})
	if err != nil || len(v.RemoteIDs) != 1 {
		t.Fatal(v, err)
	}
	_, _ = c.UpdateVideo(ctx, 2, VideoUpdate{RemoteIDs: []RemoteID{}, TagIDs: []int{}})
	_, _ = c.UpdateVideo(ctx, 2, VideoUpdate{Groups: []VideoGroupMember{{GroupID: 4, Index: 1}}, CustomFields: map[string]any{"k": "v"}})
	wantReq(t, *got, 0, "PUT", "/api/videos/2", `{"remoteIds":[{"endpoint":"e","remoteId":"x"}]}`)
	wantReq(t, *got, 1, "PUT", "/api/videos/2", `{"tagIds":[],"remoteIds":[]}`)
	wantReq(t, *got, 2, "PUT", "/api/videos/2", `{"groups":[{"groupId":4,"videoIndex":1}],"customFields":{"k":"v"}}`)
}

func TestDuplicateSearch(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"searchId":"6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b","jobId":"j-1","candidateCount":0}`)
	st, err := c.StartDuplicateSearch(ctx, DuplicateSearchOptions{MatchType: MatchPhash, Distance: 4, DurationDiff: 5, IncludePaths: []string{"/m"}})
	if err != nil || st.SearchID != "6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b" || st.JobID != "j-1" {
		t.Fatal(st, err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/duplicate-searches", `{"matchType":"phash","distance":4,"durationDiff":5,"includePaths":["/m"]}`)
	n := len(*got)
	if _, err := c.StartDuplicateSearch(ctx, DuplicateSearchOptions{MatchType: "oshash"}); err == nil || len(*got) != n {
		t.Error("unknown match type was sent")
	}

	c, got = replier(t, 200, `{"id":"6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b","status":"completed","groupCount":2,"videoCount":4,"reclaimableBytes":99}`)
	info, err := c.GetDuplicateSearch(ctx, "6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b")
	if err != nil || info.GroupCount != 2 || info.ReclaimableBytes != 99 {
		t.Fatal(info, err)
	}
	if err := c.DeleteDuplicateSearch(ctx, "6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b"); err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "GET", "/api/videos/duplicate-searches/6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b", "")
	wantReq(t, *got, 1, "DELETE", "/api/videos/duplicate-searches/6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b", "")
	if _, err := c.GetDuplicateSearch(ctx, ""); err == nil {
		t.Error("empty search id accepted")
	}
}

func TestDuplicateGroupsPage(t *testing.T) {
	var pages []string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		pages = append(pages, r.URL.Query().Get("page"))
		if r.URL.Query().Get("page") == "1" {
			_, _ = w.Write([]byte(`{"totalCount":2,"items":[{"id":1,"position":0,"status":"unresolved","keepVideoIds":[2],"fileIds":[1,2],
"videos":[{"id":2,"imagePath":"/i?access_token=tok-secret"},{"id":3}],"reclaimableBytes":10}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"totalCount":2,"items":[{"id":2,"position":1,"videos":[{"id":8},{"id":9}]}]}`))
	})
	gs, err := c.DuplicateGroups(context.Background(), "6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b", "")
	if err != nil || len(gs) != 2 || strings.Join(pages, ",") != "1,2" {
		t.Fatal(gs, pages, err)
	}
	if ids := gs[0].VideoIDs(); len(ids) != 2 || ids[0] != 2 || ids[1] != 3 || gs[0].KeepVideoIDs[0] != 2 || gs[0].ReclaimableBytes != 10 {
		t.Errorf("group = %+v", gs[0])
	}
	if strings.Contains(*gs[0].Videos[0].ImagePath, "access_token") {
		t.Error("token left in a group's video")
	}
}

func TestJobAndWait(t *testing.T) {
	polls := 0
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		polls++
		switch r.URL.Path {
		case "/api/jobs/slow":
			if polls < 3 {
				_, _ = w.Write([]byte(`{"id":"slow","status":"running","progress":0.5}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"slow","type":"scan","status":"completed","progress":1,"subTask":"Scan complete"}`))
		case "/api/jobs/bad":
			_, _ = w.Write([]byte(`{"id":"bad","type":"scan","status":"failed","error":"disk full"}`))
		case "/api/jobs/stopped":
			_, _ = w.Write([]byte(`{"id":"stopped","status":"cancelled","subTask":"cancelled by user"}`))
		default:
			w.WriteHeader(404)
		}
	})
	ctx := context.Background()
	j, err := c.WaitJob(ctx, "slow", time.Millisecond)
	if err != nil || j.Status != "completed" || j.SubTask != "Scan complete" || polls != 3 {
		t.Fatalf("slow = %+v, %v after %d polls", j, err, polls)
	}
	var je *JobError
	if _, err := c.WaitJob(ctx, "bad", time.Millisecond); !errors.As(err, &je) || je.Job.Status != "failed" || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("failed = %v", err)
	}
	if _, err := c.WaitJob(ctx, "stopped", time.Millisecond); !errors.As(err, &je) || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("cancelled = %v", err)
	}
	if _, err := c.WaitJob(ctx, "gone", time.Millisecond); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown = %v", err)
	}
	if j, err := c.WaitJob(ctx, "", time.Millisecond); err != nil || !j.Done() {
		t.Errorf("no job = %+v, %v", j, err)
	}
}

func TestWaitJobHonoursContext(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"j","status":"running"}`))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := c.WaitJob(ctx, "j", time.Hour); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Errorf("err = %v after %v", err, time.Since(start))
	}
}

func TestStartJobs(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"jobId":"j9"}`)
	for _, call := range []func() (string, error){
		func() (string, error) {
			return c.StartScan(ctx, ScanOptions{Paths: []string{"/m/a"}, GeneratePhashes: true, Rescan: true})
		},
		func() (string, error) {
			return c.StartGenerate(ctx, GenerateOptions{VideoIDs: []int{1, 2}, Phashes: true})
		},
		func() (string, error) { return c.StartMissingVideoPhashes(ctx) },
		func() (string, error) {
			return c.StartIdentify(ctx, IdentifyOptions{VideoIDs: []int{4}, MinConfidence: ptr(70), DryRun: true})
		},
	} {
		if id, err := call(); err != nil || id != "j9" {
			t.Fatal(id, err)
		}
	}
	wantReq(t, *got, 0, "POST", "/api/metadata/scan", `{"paths":["/m/a"],"rescan":true,"scanGeneratePhashes":true}`)
	_ = must(c.StartScan(ctx, ScanOptions{WholeLibrary: true}))(t)
	wantReq(t, *got, len(*got)-1, "POST", "/api/metadata/scan", `{"paths":null}`)
	wantReq(t, *got, 1, "POST", "/api/metadata/generate", `{"videoIds":[1,2],"thumbnails":false,"previews":false,"sprites":false,"vrStereo":false,"segmentCovers":false,"phashes":true,"md5":false,"imageThumbnails":false,"imagePhashes":false,"galleryThumbnails":false,"audioPhashes":false,"textPhashes":false,"overwrite":false}`)
	wantReq(t, *got, 2, "POST", "/api/jobs/generate-video-phashes", "")
	wantReq(t, *got, 3, "POST", "/api/metadata/identify", `{"videoIds":[4],"fieldStrategies":{},"minConfidence":70,"dryRun":true}`)

	// Without ids or paths Cove would work on the whole library.
	n := len(*got)
	if _, err := c.StartScan(ctx, ScanOptions{Paths: []string{"/m"}, WholeLibrary: true}); err == nil {
		t.Error("paths and WholeLibrary accepted")
	}
	if _, err := c.StartScan(ctx, ScanOptions{}); err == nil {
		t.Error("scan without paths accepted")
	}
	if _, err := c.StartGenerate(ctx, GenerateOptions{Phashes: true}); err == nil {
		t.Error("generate without ids accepted")
	}
	if _, err := c.StartIdentify(ctx, IdentifyOptions{}); err == nil {
		t.Error("identify without ids accepted")
	}
	if len(*got) != n {
		t.Error("refused jobs were still sent")
	}
}

func TestBackupStatsFolders(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"backupPath":"/backups/b.sql","sizeBytes":355,"timestamp":"2026-12-17T18:50:21Z"}`)
	b, err := c.Backup(ctx)
	if err != nil || b.Path != "/backups/b.sql" || b.SizeBytes != 355 || b.Timestamp == "" {
		t.Fatal(b, err)
	}
	wantReq(t, *got, 0, "POST", "/api/database/backup", "")

	c, got = replier(t, 200, `{"videoCount":3,"videoFileSize":486287,"videoDuration":12.5,"totalFileSize":9}`)
	s, err := c.Stats(ctx)
	if err != nil || s.VideoCount != 3 || s.VideoFileSize != 486287 || s.VideoDuration != 12.5 {
		t.Fatal(s, err)
	}
	wantReq(t, *got, 0, "GET", "/api/system/stats", "")

	c, got = replier(t, 200, `[{"name":"a","path":"/m/a","hasChildren":true}]`)
	fs, err := c.LibraryFolders(ctx, "/m dir")
	if err != nil || len(fs) != 1 || !fs[0].HasChildren {
		t.Fatal(fs, err)
	}
	if _, err := c.LibraryFolders(ctx, ""); err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "GET", "/api/metadata/library-folders?path=%2Fm+dir", "")
	wantReq(t, *got, 1, "GET", "/api/metadata/library-folders", "")

	c, _ = replier(t, 401, `{"code":"UNAUTHORIZED","message":"no"}`)
	if _, err := c.Backup(ctx); err == nil {
		t.Error("401 accepted")
	}
}

func TestMetadataServers(t *testing.T) {
	ctx := context.Background()
	c, _ := replier(t, 200, `{"scraping":{"metadataServers":[{"endpoint":"https://stashdb.org/graphql","apiKey":"SECRET","name":"StashDB"}]}}`)
	ms, err := c.MetadataServers(ctx)
	if err != nil || len(ms) != 1 || ms[0].Name != "StashDB" {
		t.Fatal(ms, err)
	}
	if b, _ := json.Marshal(ms); strings.Contains(string(b), "SECRET") {
		t.Error("API key decoded")
	}

	c, got := replier(t, 200, `[{"endpoint":"e","metadataServerName":"StashDB","id":"u1","title":"T","duration":1800,"matchCount":3,
"fingerprints":[{"algorithm":"PHASH","hash":"8aba","duration":1799}]}]`)
	ms2, err := c.SearchVideoMetadataServer(ctx, 5, MetadataSearch{Term: "a b", Endpoint: "e"})
	if err != nil || len(ms2) != 1 || *ms2[0].Duration != 1800 || ms2[0].MatchCount != 3 || *ms2[0].Fingerprints[0].Duration != 1799 || ms2[0].ServerName != "StashDB" {
		t.Fatal(ms2, err)
	}
	if _, err := c.SearchVideoMetadataServer(ctx, 5, MetadataSearch{}); err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "GET", "/api/videos/5/metadata-server/search?endpoint=e&term=a+b", "")
	wantReq(t, *got, 1, "GET", "/api/videos/5/metadata-server/search", "")

	if _, err := c.FetchMetadataServerVideos(ctx, "e", []string{"u1"}); err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 2, "POST", "/api/videos/metadata-server/find-by-ids", `{"endpoint":"e","ids":["u1"]}`)
	if _, err := c.FetchMetadataServerVideos(ctx, "", []string{"u1"}); err == nil {
		t.Error("blank endpoint accepted")
	}
	c, _ = replier(t, 500, `Configured metadata-server endpoint not found`)
	var he *HTTPError
	if _, err := c.FetchMetadataServerVideos(ctx, "x", []string{"u1"}); !errors.As(err, &he) || he.StatusCode != 500 {
		t.Errorf("unconfigured = %v", err)
	}
}

// Cove takes a scope it cannot read, or one of another kind, as everything.
func TestScopesAreNotWidened(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"jobId":"j","runId":"r"}`)
	for i, err := range []error{
		second(c.StartGenerate(ctx, GenerateOptions{Paths: []string{""}, Phashes: true, Overwrite: true})),
		second(c.StartGenerate(ctx, GenerateOptions{ImageIDs: []int{5}, Thumbnails: true})),
		second(c.StartGenerate(ctx, GenerateOptions{ImageIDs: []int{5}, ImagePhashes: true, AudioPhashes: true})),
		second(c.StartGenerate(ctx, GenerateOptions{AudioIDs: []int{5}, GalleryThumbnails: true})),
		second(c.EstimateGenerate(ctx, GenerateOptions{Paths: []string{"/"}})),
		second(c.StartScan(ctx, ScanOptions{Paths: []string{" "}})),
		second(c.StartClean(ctx, CleanOptions{})),
		second(c.StartClean(ctx, CleanOptions{Paths: []string{"/media/a", ""}})),
		second(c.StartClean(ctx, CleanOptions{Paths: []string{"/media/a"}, WholeLibrary: true})),
		second(c.ReplaceCustomFields(ctx, nil)),
		func() error {
			_, err := c.StartFileHealth(ctx, FileHealthOptions{Paths: []string{"//"}})
			return err
		}(),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(*got) != 0 {
		t.Errorf("refused calls sent %d requests", len(*got))
	}
	_ = must(c.StartGenerate(ctx, GenerateOptions{ImageIDs: []int{5}, AudioIDs: []int{6}, ImagePhashes: true, AudioPhashes: true}))(t)
	_ = must(c.StartGenerate(ctx, GenerateOptions{Paths: []string{"/media/a"}, GalleryThumbnails: true, Phashes: true}))(t)
}

func TestWaitJobRidesOutTroubleAndTellsALostJob(t *testing.T) {
	ctx := context.Background()
	n := 0
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		n++
		switch {
		case n == 1:
			_, _ = w.Write([]byte(`{"id":"j","status":"running"}`))
		case n < 5:
			w.WriteHeader(503)
		default:
			_, _ = w.Write([]byte(`{"id":"j","status":"completed"}`))
		}
	})
	if j, err := c.WaitJob(ctx, "j", time.Millisecond); err != nil || !j.Done() {
		t.Errorf("through 503s = %+v, %v", j, err)
	}
	seen := false
	lost := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if seen {
			w.WriteHeader(404)
			return
		}
		seen = true
		_, _ = w.Write([]byte(`{"id":"j","status":"running"}`))
	})
	if _, err := lost.WaitJob(ctx, "j", time.Millisecond); !errors.Is(err, ErrJobLost) || !errors.Is(err, ErrNotFound) {
		t.Errorf("a job gone meanwhile = %v", err)
	}
	if _, err := lost.WaitJob(ctx, "j", time.Millisecond); errors.Is(err, ErrJobLost) || !errors.Is(err, ErrNotFound) {
		t.Errorf("a job never seen = %v", err)
	}
}

func TestDuplicateGroupStatusAndMatchTypes(t *testing.T) {
	ctx := context.Background()
	const sid = "6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b"
	c, got := replier(t, 200, `{"items":[],"totalCount":0}`)
	_ = must(c.DuplicateGroups(ctx, sid, ""))(t)
	_ = must(c.DuplicateGroups(ctx, sid, DuplicateGroupIgnored))(t)
	_ = must(c.StartDuplicateSearch(ctx, DuplicateSearchOptions{MatchType: MatchFiles}))(t)
	noErr(t, c.SetDuplicateKeepers(ctx, sid, 4, DuplicateKeepers{FileIDs: []int{7}}))
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/videos/duplicate-searches/" + sid + "/groups?page=1&perPage=100", ""},
		{"GET", "/api/videos/duplicate-searches/" + sid + "/groups?page=1&perPage=100&status=ignored", ""},
		{"POST", "/api/videos/duplicate-searches", `{"matchType":"files","distance":0,"durationDiff":0}`},
		{"PATCH", "/api/videos/duplicate-searches/" + sid + "/groups/4", `{"keepFileIds":[7],"keepVideoIds":[]}`},
	})
	*got = nil
	_ = must(c.DuplicateGroups(ctx, sid, DuplicateGroupProcessing))(t)
	wantReqs(t, *got, []reqCase{{"GET", "/api/videos/duplicate-searches/" + sid + "/groups?page=1&perPage=100&status=queued", ""}})
	for _, bad := range []DuplicateGroupStatus{"ignord", "Queued"} {
		if second(c.DuplicateGroups(ctx, sid, bad)) == nil {
			t.Errorf("status %q accepted", bad)
		}
	}
}

func TestExactNamesAreTrimmed(t *testing.T) {
	c, got := replier(t, 200, `{"items":[{"id":1,"name":"AC\\DC"}],"totalCount":1}`)
	if tg := must(c.FindTagByName(context.Background(), ` AC\DC `))(t); tg.ID != 1 {
		t.Errorf("FindTagByName = %+v", tg)
	}
	if b := string((*got)[0].body); !strings.Contains(b, `"name":"AC\\DC"`) {
		t.Errorf("sent %s", b)
	}
}
