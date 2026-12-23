package cove

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestServerRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"level":"Info","configuredLevel":"Debug","ffmpegFound":true,"decoders":["cuda"],"entitiesRecomputed":4,"path":"/api/system/ui-assets/logo-1.png",
"enabled":true,"port":5443,"hostNames":["h"],"message":"done","backupPath":"/b","appliedMigrations":["m"],"wiped":9}`)
	noErr(t, c.Shutdown(ctx))
	if l := must(c.LogLevel(ctx))(t); l.Level != "Info" || l.Configured != "Debug" {
		t.Errorf("LogLevel = %+v", l)
	}
	_ = must(c.SetLogLevel(ctx, "Debug"))(t)
	if f := must(c.FFmpegCapabilities(ctx, true))(t); !f.Found || f.Decoders[0] != "cuda" {
		t.Errorf("FFmpegCapabilities = %+v", f)
	}
	if n := must(c.RecomputeDerivedCounts(ctx))(t); n != 4 {
		t.Errorf("RecomputeDerivedCounts = %d", n)
	}
	noErr(t, c.UpdateUIConfig(ctx, map[string]any{"title": "T"}))
	noErr(t, c.SetUIConfig(ctx, "title", "T"))
	for _, k := range []UIAssetKind{UIFavicon, UILogo, UIBackground} {
		if p := must(c.UploadUIAsset(ctx, k, "a.png", strings.NewReader("PNG")))(t); p != "/api/system/ui-assets/logo-1.png" {
			t.Errorf("UploadUIAsset = %q", p)
		}
	}
	if s := must(c.HTTPSStatus(ctx))(t); !s.Enabled || *s.Port != 5443 {
		t.Errorf("HTTPSStatus = %+v", s)
	}
	noErr(t, c.RevealFile(ctx, 3))
	noErr(t, c.RevealFolder(ctx, 4))
	if r := must(c.RestoreDatabase(ctx, "/b"))(t); r.Path != "/b" {
		t.Errorf("RestoreDatabase = %+v", r)
	}
	noErr(t, c.RestoreConfig(ctx, "/c"))
	if m := must(c.MigrateDatabase(ctx))(t); m.Applied[0] != "m" {
		t.Errorf("MigrateDatabase = %+v", m)
	}
	if w := must(c.WipeDatabase(ctx))(t); w.BackupPath != "/b" {
		t.Errorf("WipeDatabase = %+v", w)
	}
	if n := must(c.WipeEngagement(ctx))(t); n != 9 {
		t.Errorf("WipeEngagement = %d", n)
	}
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/system/shutdown", ""},
		{"GET", "/api/system/log-level", ""},
		{"PATCH", "/api/system/log-level", `{"level":"Debug"}`},
		{"GET", "/api/system/ffmpeg-capabilities?refresh=true", ""},
		{"POST", "/api/system/maintenance/recompute-derived-counts", ""},
		{"POST", "/api/system/config/ui", `{"title":"T"}`},
		{"PUT", "/api/system/config/ui/title", `"T"`},
		{"POST", "/api/system/ui/favicon", ""},
		{"POST", "/api/system/ui/logo", ""},
		{"POST", "/api/system/ui/background", ""},
		{"GET", "/api/https", ""},
		{"POST", "/api/files/3/reveal", ""},
		{"POST", "/api/files/folders/4/reveal", ""},
		{"POST", "/api/database/restore", `{"backupPath":"/b"}`},
		{"POST", "/api/database/config/restore", `{"backupPath":"/c"}`},
		{"POST", "/api/database/migrate", ""},
		{"POST", "/api/database/wipe", ""},
		{"POST", "/api/engagement/wipe-all", ""},
	})
	n := len(*got)
	for i, err := range []error{
		c.UpdateUIConfig(ctx, nil), c.SetUIConfig(ctx, "", 1), second(c.RestoreDatabase(ctx, " ")), c.RestoreConfig(ctx, ""),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}

	b, gotB := replier(t, 200, `BYTES`)
	if x, _, err := b.UIAsset(ctx, "logo-1.png"); err != nil || string(x) != "BYTES" {
		t.Errorf("UIAsset = %q, %v", x, err)
	}
	if x := must(b.HTTPSAuthority(ctx))(t); string(x) != "BYTES" {
		t.Errorf("HTTPSAuthority = %q", x)
	}
	wantReqs(t, *gotB, []reqCase{{"GET", "/api/system/ui-assets/logo-1.png", ""}, {"GET", "/api/https/ca.crt", ""}})
}

func TestDownloaderRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"isDuplicate":true,"duplicateReason":"have it","jobId":"j-1","queuedCount":1,"issues":[{"kind":"duplicate","label":"a","reason":"r"}]}`)
	if why := must(c.CheckDownload(ctx, KindImage, 3, "https://a.test/x.jpg"))(t); why != "have it" {
		t.Errorf("CheckDownload = %q", why)
	}
	if j := must(c.StartDownload(ctx, Download{DownloaderID: "d/image", URL: "https://a.test/x.jpg", Entity: KindImage, DownloadMetadata: DownloadMetadata{Apply: true, CreateTags: ptr(false)}}))(t); j != "j-1" {
		t.Errorf("StartDownload = %q", j)
	}
	b := must(c.StartDownloads(ctx, []BatchDownload{{URL: "https://a.test/y.jpg", Entity: KindImage, GalleryIDs: []int{4}}, {URL: "https://a.test/z.mp3", Entity: "Audio"}, {URL: "https://a.test/w.mp4", Entity: "Video"}}, DownloadFollowUp{ScrapeVideos: true, AllowDuplicates: true}))(t)
	if *b.JobID != "j-1" || b.Queued != 1 || b.Issues[0].Reason != "r" {
		t.Errorf("StartDownloads = %+v", b)
	}
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/system/downloaders/preflight", `{"entity":"image","entityId":3,"url":"https://a.test/x.jpg"}`},
		{"POST", "/api/system/downloaders/download", `{"downloaderId":"d/image","url":"https://a.test/x.jpg","entity":"image","autoApplyMetadata":true,"createMissingTags":false}`},
		{"POST", "/api/system/downloaders/download-batch", `{"followUp":{"scrapeVideos":true,"allowDuplicateDownloads":true},"items":[{"url":"https://a.test/y.jpg","entity":"image","galleryIds":[4],"createEntityIfMissing":true},{"url":"https://a.test/z.mp3","entity":"audio"},{"url":"https://a.test/w.mp4","entity":"video","createEntityIfMissing":true}],"preflightBeforeQueue":true}`},
	})
	if second(c.StartDownload(ctx, Download{URL: "x"})) == nil || second(c.StartDownloads(ctx, nil, DownloadFollowUp{})) == nil {
		t.Error("an empty download accepted")
	}
	l, gotL := replier(t, 200, `[{"id":"d","downloaderId":"d","qualityOptions":[{"id":"q","width":640}]}]`)
	_ = must(l.Downloaders(ctx))(t)
	if ms := must(l.MatchDownloaders(ctx, "https://a.test/x.jpg"))(t); ms[0].DownloaderID != "d" || *ms[0].Qualities[0].Width != 640 {
		t.Errorf("MatchDownloaders = %+v", ms)
	}
	wantReqs(t, *gotL, []reqCase{{"GET", "/api/system/downloaders", ""}, {"POST", "/api/system/downloaders/match", `{"url":"https://a.test/x.jpg"}`}})
}

func TestStashImportAndUpdateRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"isValid":true,"videos":3,"generatedContentFound":true,"jobId":"j-1","currentVersion":"1.9.0","message":"m","latest":{"version":"2.0.0"},"settings":{"channel":"auto"}}`)
	if p := must(c.PreviewStashImport(ctx, "/s/db"))(t); p.Videos != 3 || !p.GeneratedFound {
		t.Errorf("PreviewStashImport = %+v", p)
	}
	if j := must(c.StartStashImport(ctx, StashImport{DBPath: "/s/db", PathMappings: map[string]string{"/b": "/y", "/a": "/x"}}))(t); j != "j-1" {
		t.Errorf("StartStashImport = %q", j)
	}
	_ = must(c.StashImportResult(ctx, "j-1"))(t)
	if u := must(c.UpdateStatus(ctx))(t); u.CurrentVersion != "1.9.0" || u.Latest.Version != "2.0.0" || u.Settings.Channel != "auto" {
		t.Errorf("UpdateStatus = %+v", u)
	}
	_ = must(c.CheckForUpdate(ctx))(t)
	for _, w := range []string{"", "3:00-5:00", "02:00-02:00", "03:00", "25:00-26:00"} {
		if second(c.SaveUpdateSettings(ctx, UpdateSettings{Channel: UpdateChannelStable, CheckIntervalHours: 12, AutoUpdate: AutoUpdateOff, AutoUpdateWindow: w})) == nil {
			t.Errorf("window %q accepted", w)
		}
	}
	_ = must(c.SaveUpdateSettings(ctx, UpdateSettings{Channel: "stable", CheckIntervalHours: 12, AutoUpdate: "off", AutoUpdateWindow: "03:00-05:00"}))(t)
	if a := must(c.ApplyUpdate(ctx, "2.0.0", false))(t); a.Message != "m" {
		t.Errorf("ApplyUpdate = %+v", a)
	}
	_ = must(c.ApplyUpdate(ctx, "", true))(t)
	_ = must(c.RevertUpdate(ctx))(t)
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/stash-migration/preview", `{"stashDbPath":"/s/db"}`},
		{"POST", "/api/stash-migration/import", `{"stashDbPath":"/s/db","migrateGeneratedContent":true,"pathMappings":[{"source":"/a","target":"/x"},{"source":"/b","target":"/y"}]}`},
		{"GET", "/api/stash-migration/import/j-1", ""},
		{"GET", "/api/updates/status", ""},
		{"POST", "/api/updates/check", ""},
		{"PUT", "/api/updates/settings", `{"checkEnabled":false,"channel":"stable","checkIntervalHours":12,"showBanner":false,"autoUpdate":"off","autoUpdateWindow":"03:00-05:00"}`},
		{"POST", "/api/updates/apply", `{"force":false,"version":"2.0.0"}`},
		{"POST", "/api/updates/apply", `{"force":true}`},
		{"POST", "/api/updates/revert", ""},
	})
	if second(c.StartStashImport(ctx, StashImport{})) == nil {
		t.Error("a Stash import without a database accepted")
	}
	if second(c.SaveUpdateSettings(ctx, UpdateSettings{Channel: "auto", AutoUpdate: "all"})) == nil {
		t.Error("settings Cove would replace with its defaults accepted")
	}
}

func TestVideoListRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `[{"id":1,"imagePath":"/i?access_token=s"}]`)
	if vs := must(c.RandomVideos(ctx, "a", 3))(t); *vs[0].ImagePath != "/i" {
		t.Errorf("RandomVideos = %+v", vs)
	}
	wantReqs(t, *got, []reqCase{{"GET", "/api/videos/wall?count=3&q=a", ""}})
	p, gotP := replier(t, 200, `{"items":[{"kind":"video","id":1,"video":{"id":1,"imagePath":"/i?access_token=s"}},{"kind":"compilation","id":2,"group":{"id":2,"frontImagePath":"/g?access_token=s"}}],"totalCount":2}`)
	es, total, err := p.VideosWithGroups(ctx, VideoListFilter{Title: "t", StudioID: 1, TagIDs: []int{2, 3}, PerformerIDs: []int{4}, MinRating: 60, Organized: ptr(true), GroupID: 5, GalleryID: 6, IsVR: ptr(false)}, ListOptions{Query: "a"})
	if err != nil || total != 2 || *es[0].Video.ImagePath != "/i" || *es[1].Group.FrontImagePath != "/g" {
		t.Errorf("VideosWithGroups = %+v, %d, %v", es, total, err)
	}
	wantReqs(t, *gotP, []reqCase{{"GET", "/api/videos/with-compilations?direction=asc&galleryId=6&groupId=5&isVr=false&organized=true&page=1&perPage=1000&performerIds=4&q=a&rating=60&sort=created_at&studioId=1&tagIds=2%2C3&title=t", ""}})
}

// Cut off halfway, a restore leaves the database empty.
func TestRestoreOutlastsTheClientTimeout(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"backupPath":"/b"}`))
	})
	c := NewClient(srv.baseURL, WithHTTPClient(&http.Client{Timeout: 30 * time.Millisecond}))
	if _, err := c.RestoreDatabase(context.Background(), "/b"); err != nil {
		t.Errorf("a slow restore = %v", err)
	}
	if err := c.Health(context.Background()); !IsRetryable(err) {
		t.Errorf("a slow health check = %v, want the timeout", err)
	}
}

func TestStatusRequest(t *testing.T) {
	c, got := replier(t, 200, `{"version":"1.9.0","authEnabled":true}`)
	if s := must(c.Status(context.Background()))(t); s.Version != "1.9.0" || !s.AuthEnabled {
		t.Errorf("Status = %+v", s)
	}
	wantReqs(t, *got, []reqCase{{"GET", "/api/system/status", ""}})
}
