//go:build integration || integration_rw

package cove

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestIntegrationWreck does to the rig what cannot be taken back: it imports a
// Stash library, wipes engagement and the database, and shuts the server down.
// It backs everything up first and restores it, so the rig ends as it began.
// One test, because each step needs the state the last one left.
func TestIntegrationWreck(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	videos, _, err := c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 1})
	noErr(t, err)
	db, cfg := must(c.Backup(ctx))(t), must(c.BackupConfig(ctx))(t)
	restored := false
	restore := func(t *testing.T) {
		if restored {
			return
		}
		r := must(c.RestoreDatabase(ctx, db.Path))(t)
		if r.Path != db.Path || r.PreviousPath == nil {
			t.Errorf("RestoreDatabase = %+v", r)
		}
		noErr(t, c.RestoreConfig(ctx, cfg.Path))
		restored = true
	}
	t.Cleanup(func() { restore(t) })
	for _, s := range []struct {
		name string
		do   func(*testing.T, *Client)
	}{{"StashImport", twStashImport}, {"UIConfig", twUIConfig}, {"Downloads", twDownloads}, {"Counts", twCounts}, {"Updates", twUpdates}, {"Reveal", twReveal}, {"Wipe", twWipe}} {
		t.Run(s.name, func(t *testing.T) { s.do(t, c) })
	}
	restore(t)
	if vs, _, err := c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 1}); err != nil || len(vs) != 1 || vs[0].ID != videos[0].ID {
		t.Errorf("videos after the restore = %+v, %v", vs, err)
	}
	if fs := must(c.LibraryFolders(ctx, ""))(t); len(fs) != 2 {
		t.Errorf("library roots after the restore = %+v", fs)
	}
	if _, err := c.FindTagByName(ctx, "cove-go-it Stash Tag"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the imported tag outlived the restore: %v", err)
	}
	if m := must(c.MigrateDatabase(ctx))(t); m.Required || len(m.Applied) != 0 || len(m.Pending) != 0 {
		t.Errorf("migrating a current database = %+v", m)
	}
	t.Run("Shutdown", func(t *testing.T) { twShutdown(t, c) })
}

func twStashImport(t *testing.T, c *Client) {
	ctx := context.Background()
	const db = "/media/stash.sqlite"
	if _, err := os.Stat("dev/media/stash.sqlite"); err != nil {
		t.Skip("no Stash database; run dev/make-media.sh")
	}
	var he *HTTPError
	if _, err := c.PreviewStashImport(ctx, "/media/none"); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("preview of nothing = %v, want a 400", err)
	}
	p := must(c.PreviewStashImport(ctx, db))(t)
	if p.Tags != 1 || p.Performers != 1 || p.Studios != 1 || p.Videos != 0 {
		t.Errorf("preview = %+v", p)
	}
	job, err := c.StartStashImport(ctx, StashImport{DBPath: db, SkipGenerated: true, PathMappings: map[string]string{"/data": "/media"}})
	waitJob(t, c, job, err)
	if r := must(c.StashImportResult(ctx, job))(t); r.Tags != 1 || r.Performers != 1 || r.Studios != 1 {
		t.Errorf("import = %+v", r)
	}
	_ = must(c.FindTagByName(ctx, "cove-go-it Stash Tag"))(t)
	_ = must(c.FindPerformerByName(ctx, "cove-go-it Stash Performer"))(t)
	_ = must(c.FindStudioByName(ctx, "cove-go-it Stash Studio"))(t)
}

func twUIConfig(t *testing.T, c *Client) {
	ctx := context.Background()
	ui := func() map[string]any {
		t.Helper()
		m, _ := must(c.Config(ctx))(t)["ui"].(map[string]any)
		return m
	}
	noErr(t, c.UpdateUIConfig(ctx, map[string]any{"title": "cove-go-it", "ratingSystemOptions": map[string]any{"type": "decimal"}}))
	got := ui()
	if r, _ := got["ratingSystemOptions"].(map[string]any); got["title"] != "cove-go-it" || r["type"] != "decimal" || r["starPrecision"] == nil {
		t.Errorf("merged settings: title %v, ratings %v", got["title"], r)
	}
	noErr(t, c.SetUIConfig(ctx, "title", nil))
	if got := ui()["title"]; got != nil {
		t.Errorf("title after nil = %v", got)
	}
	var he *HTTPError
	if err := c.SetUIConfig(ctx, "noSuchSetting", 1); !errors.As(err, &he) || he.StatusCode != 400 || !strings.Contains(he.Message, "noSuchSetting") {
		t.Errorf("an unknown setting = %v, want a 400 naming it", err)
	}
	if l := must(c.SetLogLevel(ctx, "Trace"))(t); l.Level != "Trace" || l.Configured == "Trace" || l.TraceExpiresAt == nil {
		t.Errorf("trace = %+v", l)
	}
	if l := must(c.SetLogLevel(ctx, "Warning"))(t); l.Level != "Warning" || l.Configured != "Warning" {
		t.Errorf("warning = %+v", l)
	}
}

func twDownloads(t *testing.T, c *Client) {
	ctx := context.Background()
	// Cove puts downloads in the first library folder; the rig's is read-only.
	cfg := must(c.Config(ctx))(t)
	paths, _ := cfg["covePaths"].([]any)
	slices.Reverse(paths)
	_ = must(c.SaveConfig(ctx, cfg))(t)

	var b bytes.Buffer
	noErr(t, png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 32, 32))))
	var url string
	for _, k := range []UIAssetKind{UIFavicon, UIBackground, UILogo} {
		path := must(c.UploadUIAsset(ctx, k, "a.png", bytes.NewReader(b.Bytes())))(t)
		got, ct, err := c.UIAsset(ctx, path[strings.LastIndex(path, "/")+1:])
		if err != nil || !bytes.Equal(got, b.Bytes()) || ct != "image/png" {
			t.Errorf("%s asset = %d bytes, %q, %v", k, len(got), ct, err)
		}
		url = "http://localhost:5073" + path // as Cove reaches itself
	}
	ms := must(c.MatchDownloaders(ctx, url))(t)
	if len(ms) != 1 || ms[0].SupportedEntity != "Image" || ms[0].URL != url {
		t.Fatalf("MatchDownloaders = %+v", ms)
	}
	if why := must(c.CheckDownload(ctx, KindImage, 0, url))(t); why != "" {
		t.Errorf("a new download is a duplicate: %q", why)
	}
	d := Download{DownloaderID: ms[0].DownloaderID, URL: url, Entity: KindImage}
	job, err := c.StartDownload(ctx, d)
	waitJob(t, c, job, err)
	ims, _, err := c.FindImages(ctx, ImageFilter{PathIncludes: "/scratch/"}, ListOptions{PerPage: 10})
	if err != nil || len(ims) != 1 || ims[0].Files[0].Width != 32 {
		t.Fatalf("downloaded image = %+v, %v", ims, err)
	}
	if why := must(c.CheckDownload(ctx, KindImage, 0, url))(t); why == "" {
		t.Error("the same download again is not a duplicate")
	}
	if _, err := c.StartDownload(ctx, d); !errors.Is(err, ErrConflict) {
		t.Errorf("the same download again = %v, want ErrConflict", err)
	}
	r := must(c.StartDownloads(ctx, []BatchDownload{{URL: url, Entity: KindImage}}, DownloadFollowUp{}))(t)
	if r.JobID != nil || r.Queued != 0 || len(r.Issues) != 1 {
		t.Errorf("a batch of a duplicate = %+v", r)
	}
	noErr(t, c.DeleteImage(ctx, ims[0].ID, MediaDeletion{Files: true, Generated: true}))
	r = must(c.StartDownloads(ctx, []BatchDownload{{URL: url, Entity: KindImage}}, DownloadFollowUp{}))(t)
	if r.JobID == nil {
		t.Fatalf("a batch of a new image = %+v", r)
	}
	waitJob(t, c, *r.JobID, nil)
	ims, _, err = c.FindImages(ctx, ImageFilter{PathIncludes: "/scratch/"}, ListOptions{PerPage: 10})
	if err != nil || len(ims) != 1 {
		t.Fatalf("image downloaded in a batch = %+v, %v", ims, err)
	}
	noErr(t, c.DeleteImage(ctx, ims[0].ID, MediaDeletion{Files: true, Generated: true}))
}

func twCounts(t *testing.T, c *Client) {
	ctx := context.Background()
	if n := must(c.RecomputeDerivedCounts(ctx))(t); n == 0 {
		t.Error("recounted nothing")
	}
	id := rigVideos(t, c, 1)[0].ID
	noErr(t, c.RecordPlay(ctx, id))
	_ = must(c.AddLike(ctx, KindVideo, id))(t)
	_ = must(c.SetRating(ctx, KindVideo, id, "", 80))(t)
	if n := must(c.WipeEngagement(ctx))(t); n == 0 {
		t.Error("wiped nothing")
	}
	if e := must(c.Engagement(ctx, KindVideo, id))(t); e.PlayCount != 0 || e.LikeCount != 1 || e.Rating == nil || *e.Rating != 80 {
		t.Errorf("engagement after a wipe = %+v, want the like and rating only", e)
	}
}

func twUpdates(t *testing.T, c *Client) {
	ctx := context.Background()
	s := must(c.UpdateStatus(ctx))(t).Settings
	s.CheckIntervalHours, s.ShowBanner = 48, false
	if got := must(c.SaveUpdateSettings(ctx, s))(t).Settings; got != s {
		t.Errorf("settings = %+v, want %+v", got, s)
	}
	var he *HTTPError
	if _, err := c.ApplyUpdate(ctx, "", false); !errors.As(err, &he) || he.StatusCode != 400 || !strings.Contains(he.Message, "container") {
		t.Errorf("updating a container = %v, want a 400 saying so", err)
	}
	if _, err := c.RevertUpdate(ctx); !errors.Is(err, ErrConflict) {
		t.Errorf("reverting no update = %v, want ErrConflict", err)
	}
}

func twReveal(t *testing.T, c *Client) {
	ctx := context.Background()
	file := rigVideos(t, c, 1)[0].Files[0].ID
	var he *HTTPError
	if err := c.RevealFile(ctx, file); !errors.As(err, &he) || he.StatusCode != 500 {
		t.Errorf("a file manager in a container = %v, want a 500", err)
	}
	if err := c.RevealFile(ctx, 1<<30); !errors.Is(err, ErrNotFound) {
		t.Errorf("revealing a missing file = %v", err)
	}
	if err := c.RevealFolder(ctx, 1<<30); !errors.Is(err, ErrNotFound) {
		t.Errorf("revealing a missing folder = %v", err)
	}
}

func twWipe(t *testing.T, c *Client) {
	ctx := context.Background()
	if w := must(c.WipeDatabase(ctx))(t); w.BackupPath == "" || w.ConfigBackupPath == nil {
		t.Errorf("wipe without backups: %+v", w)
	}
	if n := must(c.VideoTotals(ctx, VideoFilter{}))(t); n.Count != 0 {
		t.Errorf("%d videos after a wipe", n.Count)
	}
	if _, err := c.FindTagByName(ctx, "cove-go-it Stash Tag"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a tag after a wipe = %v", err)
	}
	if err := c.RestoreConfig(ctx, "/backups/none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("restoring no configuration = %v", err)
	}
}

func twShutdown(t *testing.T, c *Client) {
	ctx := context.Background()
	noErr(t, c.Shutdown(ctx))
	went := false
	for range 240 { // Docker starts it again
		err := c.Health(ctx)
		if went && err == nil {
			return
		}
		went = went || err != nil
		time.Sleep(250 * time.Millisecond)
	}
	t.Errorf("a minute after the shutdown: went down %v, health %v", went, c.Health(ctx))
}
