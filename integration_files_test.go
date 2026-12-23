//go:build integration || integration_rw

package cove

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests move, merge and delete real files, so they work in the rig's
// writable library: dev/scratch on the host, /scratch in the container
// (COVE_SCRATCH_DIR and COVE_SCRATCH_PATH override). Each test makes its own
// clips there, from a copy of a clip in dev/media made unique, and removes
// everything it made.

const pollEvery = 500 * time.Millisecond

type scratch struct {
	t         *testing.T
	c         *Client
	host, box string // the test's folder, as the host and as Cove see it
}

func newScratch(t *testing.T) *scratch {
	t.Helper()
	c := writeClient(t)
	root := os.Getenv("COVE_SCRATCH_DIR")
	if root == "" {
		root = "dev/scratch"
	}
	if _, err := os.Stat(root); err != nil {
		t.Skipf("no scratch library (%v); run dev/reset.sh", err)
	}
	boxRoot := os.Getenv("COVE_SCRATCH_PATH")
	if boxRoot == "" {
		boxRoot = "/scratch"
	}
	name := "it-" + randHex(4)
	s := &scratch{t: t, c: c, host: filepath.Join(root, name), box: boxRoot + "/" + name}
	if err := os.MkdirAll(s.host, 0o777); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(s.host, 0o777)
	t.Cleanup(func() { _ = os.RemoveAll(s.host) })
	t.Cleanup(s.forget)
	return s
}

// randHex has a g for every e: Cove's text search does not find 29e1c2, whose
// start it reads as a number.
func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return strings.ReplaceAll(hex.EncodeToString(b), "e", "g")
}

// forget deletes, from Cove and disk, every video and text under the folder.
func (s *scratch) forget() {
	ctx := context.Background()
	vs, _ := s.c.FindAllVideos(ctx, VideoFilter{PathIncludes: s.box + "/"}, nil)
	for _, v := range vs {
		_ = s.c.DeleteVideo(ctx, v.ID, VideoDeletion{Files: true})
	}
	ts, _ := s.c.FindTextsByPath(ctx, s.box+"/")
	for _, tx := range ts {
		_ = s.c.DeleteText(ctx, tx.ID, MediaDeletion{})
	}
}

// dir makes a subfolder and returns its host and Cove paths.
func (s *scratch) dir(name string) (host, box string) {
	s.t.Helper()
	host = filepath.Join(s.host, name)
	if err := os.MkdirAll(host, 0o777); err != nil {
		s.t.Fatal(err)
	}
	_ = os.Chmod(host, 0o777)
	return host, s.box + "/" + name
}

func sourceClip(t *testing.T) []byte {
	t.Helper()
	path := os.Getenv("COVE_IT_CLIP")
	if path == "" {
		var best string
		var size int64
		ms, _ := filepath.Glob("dev/media/*.mp4")
		for _, m := range ms {
			if fi, err := os.Stat(m); err == nil && (best == "" || fi.Size() < size) {
				best, size = m, fi.Size()
			}
		}
		path = best
	}
	if path == "" {
		t.Skip("no mp4 in dev/media; run dev/make-media.sh")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// clip writes a clip no other has the bytes of (Cove would attach an exact
// copy to the video that has them): the source plus a trailing mp4 "free"
// atom of random bytes, which changes every file hash but not the frames.
// It is dated a minute back, because Cove defers files modified a moment ago.
func (s *scratch) clip(dirHost, name string) string {
	s.t.Helper()
	b := append([]byte(nil), sourceClip(s.t)...)
	atom := append([]byte{0, 0, 0, 16, 'f', 'r', 'e', 'e'}, make([]byte, 8)...)
	_, _ = rand.Read(atom[8:])
	b = append(b, atom...)
	path := filepath.Join(dirHost, name)
	if err := os.WriteFile(path, b, 0o666); err != nil {
		s.t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		s.t.Fatal(err)
	}
	return path
}

func (s *scratch) scan(ctx context.Context, boxPaths ...string) {
	s.t.Helper()
	id, err := s.c.StartScan(ctx, ScanOptions{Paths: boxPaths, GeneratePhashes: true, GenerateMD5: true})
	noErr(s.t, err)
	wctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if _, err := s.c.WaitJob(wctx, id, pollEvery); err != nil {
		s.t.Fatal(err)
	}
}

// video returns the video owning the file at a Cove path, in full.
func (s *scratch) video(ctx context.Context, boxPath string) *Video {
	s.t.Helper()
	v, err := s.c.FindVideoByPath(ctx, boxPath)
	if err != nil {
		s.t.Fatalf("no video at %s: %v", boxPath, err)
	}
	return must(s.c.GetVideo(ctx, v.ID))(s.t)
}

func goneFromDisk(t *testing.T, path string) {
	t.Helper()
	// Cove deletes bytes a few seconds after it answers.
	for range 40 {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(pollEvery)
	}
	t.Errorf("%s still on disk", path)
}

func TestIntegrationVideoFileOps(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	host, box := s.dir("ops")
	var paths [3]string
	for i, n := range []string{"a.mp4", "b.mp4", "c.mp4"} {
		s.clip(host, n)
		paths[i] = box + "/" + n
	}
	s.scan(ctx, box)
	a, b, cv := s.video(ctx, paths[0]), s.video(ctx, paths[1]), s.video(ctx, paths[2])
	fa, fb := a.Files[0], b.Files[0]
	if fa.Format == "" || fa.VideoCodec == "" || fa.Duration <= 0 || fa.Fingerprint("oshash") == "" || fa.Fingerprint("phash") == "" || fa.Fingerprint("md5") == "" {
		t.Fatalf("file read = %+v", fa)
	}

	itDuplicates(t, c, box, cv.ID)

	as := must(c.AssessMerge(ctx, a.ID, []int{b.ID}))(t)
	if len(as) != 1 || as[0].VideoID != b.ID {
		t.Errorf("assess = %+v", as)
	}

	// Merge b into a: a keeps its primary and gains b's file.
	merged := must(c.MergeVideos(ctx, a.ID, []int{b.ID}, MergeOptions{}))(t)
	if len(merged.Files) != 2 || *merged.PrimaryFileID != fa.ID {
		t.Fatalf("merged = %+v", merged)
	}
	if _, err := c.GetVideo(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("merged-away video = %v, want ErrNotFound", err)
	}

	// Set b's file primary; a stale expectation is a conflict.
	noErr(t, c.SetPrimaryFile(ctx, a.ID, fb.ID, fa.ID))
	if got := must(c.GetVideo(ctx, a.ID))(t); *got.PrimaryFileID != fb.ID {
		t.Errorf("primary = %d, want %d", *got.PrimaryFileID, fb.ID)
	}
	if err := c.SetPrimaryFile(ctx, a.ID, fa.ID, fa.ID); !errors.Is(err, ErrConflict) {
		t.Errorf("stale primary = %v, want ErrConflict", err)
	}
	// A primary file cannot be assigned away or deleted.
	if err := c.AssignFile(ctx, cv.ID, fb.ID); !errors.Is(err, ErrConflict) {
		t.Errorf("assign a primary = %v, want ErrConflict", err)
	}
	if _, err := c.DeleteFiles(ctx, []int{fb.ID}); !errors.Is(err, ErrConflict) {
		t.Errorf("delete a primary = %v, want ErrConflict", err)
	}

	noErr(t, c.SetPrimaryFile(ctx, a.ID, fa.ID, fb.ID))
	noErr(t, c.AssignFile(ctx, cv.ID, fb.ID))
	if got := must(c.GetVideo(ctx, cv.ID))(t); len(got.Files) != 2 {
		t.Errorf("after assign: %d files", len(got.Files))
	}
	newID := must(c.SplitFile(ctx, cv.ID, fb.ID, SplitOptions{Title: "cove-go-it split"}))(t)
	if got := must(c.GetVideo(ctx, newID))(t); len(got.Files) != 1 || got.Files[0].ID != fb.ID {
		t.Errorf("split video = %+v", got.Files)
	}

	// Re-attach, then delete the extra file from disk.
	noErr(t, mergeInto(ctx, c, cv.ID, newID))
	n, err := c.DeleteFiles(ctx, []int{fb.ID})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	goneFromDisk(t, filepath.Join(host, "b.mp4"))
	if got := must(c.GetVideo(ctx, cv.ID))(t); len(got.Files) != 1 {
		t.Errorf("after delete: %d files", len(got.Files))
	}

	itRemoteIDsAndDeletes(t, s, host, a.ID, cv.ID)
}

func itRemoteIDsAndDeletes(t *testing.T, s *scratch, host string, aID, cID int) {
	ctx := context.Background()
	c := s.c
	// Remote ids: replace, read back, clear.
	re := []RemoteID{{Endpoint: "https://example.invalid/graphql", RemoteID: "cove-go-it-1"}}
	if got := must(c.UpdateVideo(ctx, aID, VideoUpdate{RemoteIDs: re}))(t); len(got.RemoteIDs) != 1 || got.RemoteIDs[0] != re[0] {
		t.Errorf("set remote ids = %+v", got.RemoteIDs)
	}
	if got := must(c.UpdateVideo(ctx, aID, VideoUpdate{RemoteIDs: []RemoteID{}}))(t); len(got.RemoteIDs) != 0 {
		t.Errorf("cleared remote ids = %+v", got.RemoteIDs)
	}

	jid := must(c.RescanVideo(ctx, aID))(t)
	if j := must(c.WaitJob(ctx, jid, pollEvery))(t); j.Status != "completed" {
		t.Errorf("rescan = %+v", j)
	}

	// Delete a whole video, bytes included.
	noErr(t, c.DeleteVideo(ctx, aID, VideoDeletion{Files: true}))
	goneFromDisk(t, filepath.Join(host, "a.mp4"))
	if err := c.DeleteVideo(ctx, aID, VideoDeletion{Files: true}); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice = %v, want ErrNotFound", err)
	}
	noErr(t, c.DeleteVideo(ctx, cID, VideoDeletion{})) // leaves c.mp4 on disk
	if _, err := os.Stat(filepath.Join(host, "c.mp4")); err != nil {
		t.Errorf("deleteFile=false removed the file: %v", err)
	}
}

func mergeInto(ctx context.Context, c *Client, target, source int) error {
	_, err := c.MergeVideos(ctx, target, []int{source}, MergeOptions{})
	return err
}

func TestIntegrationMergeRemoveDeletesFiles(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	host, box := s.dir("merge")
	s.clip(host, "keep.mp4")
	s.clip(host, "drop.mp4")
	s.scan(ctx, box)
	keep, drop := s.video(ctx, box+"/keep.mp4"), s.video(ctx, box+"/drop.mp4")
	title := "cove-go-it-source-title"
	_, err := s.c.UpdateVideo(ctx, drop.ID, VideoUpdate{Title: &title})
	noErr(t, err)

	v := must(s.c.MergeVideos(ctx, keep.ID, []int{drop.ID}, MergeOptions{
		FileHandling: MergeRemove, DeleteFiles: true,
		Metadata: &MergeMetadata{Fields: map[string]string{"title": "source"}},
	}))(t)
	if len(v.Files) != 1 || v.Title == nil || *v.Title != title {
		t.Errorf("merged = files %d title %v", len(v.Files), v.Title)
	}
	goneFromDisk(t, filepath.Join(host, "drop.mp4"))
}

func TestIntegrationMoveFiles(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	hostA, boxA := s.dir("a")
	hostB, boxB := s.dir("b")
	_, boxDst := s.dir("dst")
	s.clip(hostA, "same.mp4")
	s.clip(hostB, "same.mp4")
	s.clip(hostA, "other.mp4")
	// A sidecar, which a library scan imports as a text item.
	if err := os.WriteFile(filepath.Join(hostA, "other.en.srt"), []byte("1\n00:00:00,000 --> 00:00:01,000\nhello\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	_ = os.Chtimes(filepath.Join(hostA, "other.en.srt"), old, old)
	s.scan(ctx, s.box)

	x, y, o := s.video(ctx, boxA+"/same.mp4"), s.video(ctx, boxB+"/same.mp4"), s.video(ctx, boxA+"/other.mp4")

	r, err := c.MoveFiles(ctx, []int{x.Files[0].ID}, boxDst)
	if err != nil || r.Moved != 1 || r.Total != 1 {
		t.Fatal(r, err)
	}
	if got := must(c.GetVideo(ctx, x.ID))(t); got.Files[0].Path != boxDst+"/same.mp4" {
		t.Errorf("moved to %s", got.Files[0].Path)
	}
	if _, err := os.Stat(filepath.Join(s.host, "dst", "same.mp4")); err != nil {
		t.Errorf("not on disk: %v", err)
	}
	// Same basename already there: a 200 that moved nothing.
	r, err = c.MoveFiles(ctx, []int{y.Files[0].ID}, boxDst)
	if !errors.Is(err, ErrIncomplete) || r.Moved != 0 {
		t.Errorf("name conflict = %+v, %v; want ErrIncomplete", r, err)
	}
	// A file moved to the folder it is in is the same answer.
	if r, err = c.MoveFiles(ctx, []int{y.Files[0].ID}, boxB); !errors.Is(err, ErrIncomplete) || r.Moved != 0 {
		t.Errorf("move in place = %+v, %v; want ErrIncomplete", r, err)
	}
	var he *HTTPError
	if _, err = c.MoveFiles(ctx, []int{y.Files[0].ID}, s.box+"/no-such-dir"); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("missing destination = %v, want 400", err)
	}

	// Move the video, then its sidecar by the text's own file id, and rescan.
	_, err = c.MoveFiles(ctx, []int{o.Files[0].ID}, boxDst)
	noErr(t, err)
	tx := must(c.FindTextByPath(ctx, boxA+"/other.en.srt"))(t)
	_, err = c.MoveFiles(ctx, []int{tx.Files[0].ID}, boxDst)
	noErr(t, err)
	if got := must(c.FindTextByPath(ctx, boxDst+"/other.en.srt"))(t); got.ID != tx.ID {
		t.Errorf("text after move = %+v", got)
	}
	jid := must(c.RescanVideo(ctx, o.ID))(t)
	if _, err := c.WaitJob(ctx, jid, pollEvery); err != nil {
		t.Fatal(err)
	}
	got := must(c.GetVideo(ctx, o.ID))(t)
	if caps := got.Files[0].Captions; len(caps) != 1 || caps[0].LanguageCode != "en" {
		t.Errorf("captions after rescan = %+v", caps)
	}
	if _, err := c.FindTextByPath(ctx, boxA+"/nothing.srt"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing text = %v", err)
	}
}

func TestIntegrationUpdatedAfter(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	future, err := c.FindAllVideos(ctx, VideoFilter{UpdatedAfter: time.Now().Add(time.Hour)}, nil)
	noErr(t, err)
	past, err := c.FindAllVideos(ctx, VideoFilter{UpdatedAfter: time.Now().Add(-100 * 24 * time.Hour)}, nil)
	noErr(t, err)
	if len(future) != 0 || len(past) == 0 {
		t.Errorf("updatedAfter: %d in the future, %d in the past", len(future), len(past))
	}
}

func TestIntegrationVideoRead(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	v := must(c.GetVideo(ctx, rigVideos(t, c, 1)[0].ID))(t)
	f := v.PrimaryFile()
	if f == nil || f.Format == "" || f.VideoCodec == "" || f.AudioCodec == "" || f.FrameRate <= 0 || f.BitRate <= 0 || f.Duration <= 0 || f.Size <= 0 || f.Basename == "" {
		t.Errorf("primary file = %+v", f)
	}
	if f.Fingerprint("oshash") == "" {
		t.Error("no oshash")
	}
}

func TestIntegrationSystem(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	st := must(c.Stats(ctx))(t)
	_, total, err := c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 1})
	noErr(t, err)
	if st.VideoCount != total || st.VideoFileSize <= 0 || st.VideoDuration <= 0 {
		t.Errorf("stats = %+v, %d videos", st, total)
	}
	roots := must(c.LibraryFolders(ctx, ""))(t)
	if len(roots) == 0 {
		t.Fatal("no library roots")
	}
	if _, err := c.LibraryFolders(ctx, roots[0].Path); err != nil {
		t.Error(err)
	}
	if _, err := c.GetJob(ctx, "no-such-job"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown job = %v, want ErrNotFound", err)
	}
	if ms, err := c.MetadataServers(ctx); err != nil {
		t.Error(err)
	} else if len(ms) == 0 {
		// Nothing configured on the rig: a search finds nothing, and a lookup
		// on an unconfigured endpoint is a server error.
		id := rigVideos(t, c, 1)[0].ID
		if got, err := c.SearchVideoMetadataServer(ctx, id, MetadataSearch{Term: "x"}); err != nil || len(got) != 0 {
			t.Errorf("search = %v, %v", got, err)
		}
		var he *HTTPError
		if _, err := c.FetchMetadataServerVideos(ctx, "https://example.invalid/graphql", []string{"x"}); !errors.As(err, &he) {
			t.Errorf("unconfigured lookup = %v", err)
		}
	}
}

func TestIntegrationMissingPhashes(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	j := must(c.StartMissingVideoPhashes(ctx))(t)
	if _, err := c.WaitJob(ctx, j, pollEvery); err != nil {
		t.Error(err)
	}
}

func TestIntegrationBackup(t *testing.T) {
	c := writeClient(t)
	b, err := c.Backup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(b.Path, ".sql") || b.SizeBytes <= 0 || b.Timestamp == "" {
		t.Errorf("backup = %+v", b)
	}
}

func TestIntegrationLogin(t *testing.T) {
	user, pass := os.Getenv("COVE_USER"), os.Getenv("COVE_PASSWORD")
	if user == "" || pass == "" {
		t.Skip("COVE_USER and COVE_PASSWORD not set")
	}
	ctx := context.Background()
	signInTurn(5)
	c := NewClient(client(t).baseURL, WithLogin(user, pass))
	id := rigVideos(t, client(t), 1)[0].ID
	for range 3 {
		if _, err := c.GetVideo(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if c.jwt == "" || c.refresh == "" || !c.renewAt.After(time.Now().Add(5*time.Minute)) {
		t.Errorf("session token renewal at %v", c.renewAt)
	}
	// Cove drops the session on a 401; a stale token recovers by logging in.
	c.jwt = "stale"
	if _, err := c.GetVideo(ctx, id); err != nil {
		t.Errorf("after a stale token: %v", err)
	}
	// Near its end the session is renewed, not replaced.
	c.pass, c.renewAt = "not needed", time.Now()
	if _, err := c.GetVideo(ctx, id); err != nil {
		t.Errorf("renewing the session: %v", err)
	}
	bad := NewClient(c.baseURL, WithLogin(user, pass+"x"))
	_, err := bad.GetVideo(ctx, id)
	var he *HTTPError
	if !errors.As(err, &he) || he.StatusCode != 401 || strings.Contains(err.Error(), pass) {
		t.Errorf("bad password = %v", err)
	}
}

func itDuplicates(t *testing.T, c *Client, box string, cvID int) {
	ctx := context.Background()
	// Duplicates: the clips differ in bytes but not in frames.
	srch := must(c.StartDuplicateSearch(ctx, DuplicateSearchOptions{MatchType: MatchPhash, IncludePaths: []string{box}}))(t)
	t.Cleanup(func() { _ = c.DeleteDuplicateSearch(ctx, srch.SearchID) })
	if _, err := c.WaitJob(ctx, srch.JobID, pollEvery); err != nil {
		t.Fatal(err)
	}
	groups := must(c.DuplicateGroups(ctx, srch.SearchID, ""))(t)
	if len(groups) != 1 || len(groups[0].Videos) != 3 || !slices.Contains(groups[0].VideoIDs(), cvID) {
		t.Errorf("phash groups = %+v", groups)
	}
	if info := must(c.GetDuplicateSearch(ctx, srch.SearchID))(t); info.GroupCount != 1 || info.Status != "completed" {
		t.Errorf("search info = %+v", info)
	}
	if err := c.DeleteDuplicateSearch(ctx, srch.SearchID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetDuplicateSearch(ctx, srch.SearchID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted search = %v, want ErrNotFound", err)
	}
}

func TestIntegrationVideoCreateAndCovers(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	host, box := s.dir("create")
	s.clip(host, "from-file.mp4")
	v := must(c.CreateVideoFromFile(ctx, box+"/from-file.mp4"))(t)
	if v.PrimaryFile() == nil || v.PrimaryFile().Path != box+"/from-file.mp4" {
		t.Fatalf("imported video = %+v", v)
	}
	if _, err := c.CreateVideoFromFile(ctx, box+"/missing.mp4"); err == nil {
		t.Error("importing a missing file succeeded")
	}

	tot := must(c.VideoTotals(ctx, VideoFilter{PathIncludes: box + "/"}))(t)
	ids := must(c.FindVideoIDs(ctx, VideoFilter{PathIncludes: box + "/"}))(t)
	if tot.Count != 1 || tot.FileSize <= 0 || tot.DurationSec <= 0 || len(ids) != 1 || ids[0] != v.ID {
		t.Errorf("totals %+v, ids %v", tot, ids)
	}

	at := 2.0
	noErr(t, c.GenerateVideoScreenshot(ctx, v.ID, &at))
	noErr(t, c.SetVideoCoverFromFrame(ctx, v.ID, &at))
	if got := must(c.GetVideo(ctx, v.ID))(t); got.ImagePath == nil {
		t.Error("no cover after SetVideoCoverFromFrame")
	}
	noErr(t, c.DeleteEntityImage(ctx, KindVideo, v.ID))
	cmp := must(c.CompareVideoCover(ctx, v.ID, "https://img.invalid/cover.jpg"))(t)
	if cmp.Verdict != "unavailable" {
		t.Errorf("comparison with an unreachable image = %+v", cmp)
	}

	bare := must(c.CreateVideo(ctx, VideoCreate{Title: "cove-go-it bare", Organized: true}))(t)
	if bare.Title == nil || *bare.Title != "cove-go-it bare" || !bare.Organized || len(bare.Files) != 0 {
		t.Errorf("created video = %+v", bare)
	}
	job := must(c.DeleteVideos(ctx, []int{bare.ID, v.ID}, VideoDeletion{Files: true, Generated: true}))(t)
	if _, err := c.WaitJob(ctx, job, pollEvery); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{bare.ID, v.ID} {
		if _, err := c.GetVideo(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleted video %d = %v", id, err)
		}
	}
}

func TestIntegrationDuplicateWorkflow(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	host, box := s.dir("dupes")
	s.clip(host, "keep.mp4")
	s.clip(host, "lose.mp4")
	s.scan(ctx, box)
	keep, lose := s.video(ctx, box+"/keep.mp4"), s.video(ctx, box+"/lose.mp4")

	srch := must(c.StartDuplicateSearch(ctx, DuplicateSearchOptions{MatchType: MatchPhash, IncludePaths: []string{box},
		KeeperRules: []KeeperRule{{Type: "path", Values: []string{"/keep."}}}}))(t)
	t.Cleanup(func() { _ = c.DeleteDuplicateSearch(context.Background(), srch.SearchID) })
	if _, err := c.WaitJob(ctx, srch.JobID, pollEvery); err != nil {
		t.Fatal(err)
	}
	ss := must(c.DuplicateSearches(ctx, 20))(t)
	if !slices.ContainsFunc(ss, func(x DuplicateSearchSummary) bool { return x.ID == srch.SearchID && x.Scoped }) {
		t.Errorf("searches = %+v", ss)
	}
	groups := must(c.DuplicateGroups(ctx, srch.SearchID, ""))(t)
	if len(groups) != 1 || len(groups[0].Videos) != 2 {
		t.Fatalf("groups = %+v", groups)
	}
	g := groups[0]
	if !slices.Equal(g.KeepVideoIDs, []int{keep.ID}) {
		t.Errorf("path rule kept %v, want %d", g.KeepVideoIDs, keep.ID)
	}

	noErr(t, c.SetDuplicateKeepers(ctx, srch.SearchID, g.ID, DuplicateKeepers{VideoIDs: []int{lose.ID}}))
	if got := must(c.DuplicateGroups(ctx, srch.SearchID, ""))(t)[0]; !slices.Equal(got.KeepVideoIDs, []int{lose.ID}) {
		t.Errorf("after a choice keep = %v", got.KeepVideoIDs)
	}
	ks, err := c.SelectDuplicateKeepers(ctx, srch.SearchID, KeeperSelection{Rules: []KeeperRule{{Type: "path", Values: []string{"/keep."}}}, OverwriteManual: true})
	if err != nil || ks.Updated != 1 || ks.Changed != 1 {
		t.Errorf("select keepers = %+v, %v", ks, err)
	}
	noErr(t, c.IgnoreDuplicateGroup(ctx, srch.SearchID, g.ID))
	if info := must(c.GetDuplicateSearch(ctx, srch.SearchID))(t); info.Counts.Ignored != 1 {
		t.Errorf("after ignoring counts = %+v", info.Counts)
	}
	noErr(t, c.RestoreDuplicateGroup(ctx, srch.SearchID, g.ID))

	q, err := c.ResolveDuplicates(ctx, srch.SearchID, DuplicateResolution{GroupIDs: []int{g.ID}, DeleteFiles: true})
	if err != nil || q.Groups != 1 || q.JobID == "" {
		t.Fatalf("resolve = %+v, %v", q, err)
	}
	if _, err := c.WaitJob(ctx, q.JobID, pollEvery); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetVideo(ctx, lose.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("resolved duplicate = %v, want ErrNotFound", err)
	}
	if _, err := c.GetVideo(ctx, keep.ID); err != nil {
		t.Errorf("kept video: %v", err)
	}
	if info := must(c.GetDuplicateSearch(ctx, srch.SearchID))(t); info.Counts.Resolved != 1 || info.RemovedVideoCount != 1 {
		t.Errorf("after resolving = %+v", info)
	}
}

func TestIntegrationDuplicateMergeAttach(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	host, box := s.dir("attach")
	s.clip(host, "keep.mp4")
	s.clip(host, "lose.mp4")
	s.scan(ctx, box)
	keep, lose := s.video(ctx, box+"/keep.mp4"), s.video(ctx, box+"/lose.mp4")

	srch := must(c.StartDuplicateSearch(ctx, DuplicateSearchOptions{MatchType: MatchPhash, IncludePaths: []string{box},
		KeeperRules: []KeeperRule{{Type: "path", Values: []string{"/keep."}}}}))(t)
	t.Cleanup(func() { _ = c.DeleteDuplicateSearch(context.Background(), srch.SearchID) })
	if _, err := c.WaitJob(ctx, srch.JobID, pollEvery); err != nil {
		t.Fatal(err)
	}
	groups := must(c.DuplicateGroups(ctx, srch.SearchID, ""))(t)
	if len(groups) != 1 {
		t.Fatalf("groups = %+v", groups)
	}
	q, err := c.ResolveDuplicates(ctx, srch.SearchID, DuplicateResolution{GroupIDs: []int{groups[0].ID}, Action: "merge", FileHandling: "attach"})
	noErr(t, err)
	if _, err := c.WaitJob(ctx, q.JobID, pollEvery); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetVideo(ctx, lose.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("merged copy = %v, want ErrNotFound", err)
	}
	if v := must(c.GetVideo(ctx, keep.ID))(t); len(v.Files) != 2 {
		t.Errorf("kept video has %d files, want both", len(v.Files))
	}
}

func TestIntegrationMaintenance(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	wait := func(id string, err error) *Job {
		t.Helper()
		noErr(t, err)
		j, err := c.WaitJob(ctx, id, pollEvery)
		noErr(t, err)
		return j
	}
	backup := wait(c.StartBackup(ctx))
	if p := must(c.LatestBackup(ctx))(t); !strings.HasSuffix(p, ".sql") {
		t.Errorf("latest backup = %q", p)
	}
	if b := must(c.BackupConfig(ctx))(t); b.Path == "" || b.SizeBytes <= 0 {
		t.Errorf("config backup = %+v", b)
	}
	if p := must(c.LatestConfigBackup(ctx))(t); p == "" {
		t.Error("no latest config backup")
	}
	wait(c.StartOptimize(ctx))
	wait(c.StartGenerateThumbnails(ctx))
	wait(c.StartScan(ctx, ScanOptions{WholeLibrary: true}))
	wait(c.StartMissingImagePhashes(ctx))
	wait(c.StartClean(ctx, CleanOptions{Paths: []string{s.box}, DryRun: true}))
	wait(c.StartCleanGenerated(ctx))
	wait(c.StartExport(ctx, ExportOptions{SkipGalleries: true, SkipGroups: true}))
	var newest string
	for _, e := range must(c.Browse(ctx, "/generated/export"))(t) {
		if name := filepath.Base(e.Path); strings.HasPrefix(name, "cove-export-") && strings.HasSuffix(name, ".json") && e.Path > newest {
			newest = e.Path
		}
	}
	if newest == "" {
		t.Fatal("no export file in /generated/export")
	}
	wait(c.StartImport(ctx, ImportOptions{Path: newest}))
	if _, err := c.StartImport(ctx, ImportOptions{Path: s.box + "/missing.json"}); err == nil {
		t.Error("importing a missing file was accepted")
	}

	hist := must(c.JobHistory(ctx))(t)
	if !slices.ContainsFunc(hist, func(j Job) bool { return j.ID == backup.ID }) {
		t.Errorf("history lacks the backup job %s", backup.ID)
	}
	if _, err := c.Jobs(ctx); err != nil {
		t.Error(err)
	}
	if r, err := c.JobRequest(ctx, backup.ID); err != nil || r.Path != "/api/jobs/backup" {
		t.Errorf("job request = %+v, %v", r, err)
	}
	wait(c.RetryJob(ctx, backup.ID))
	if err := c.CancelJob(ctx, backup.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cancelling a finished job = %v, want ErrNotFound", err)
	}
	if err := c.MoveJob(ctx, backup.ID, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("moving a finished job = %v, want ErrNotFound", err)
	}

	est := must(c.EstimateGenerate(ctx, GenerateOptions{Paths: []string{"/media"}, Thumbnails: true, Phashes: true}))(t)
	if est.Thumbnails == nil || est.Phashes == nil || est.Thumbnails.Total == 0 {
		t.Errorf("estimate = %+v", est)
	}
	if cs, err := c.PathsCaseSensitive(ctx); err != nil || !cs {
		t.Errorf("case sensitive = %v, %v (the rig runs on Linux)", cs, err)
	}

	host, box := s.dir("fp")
	s.clip(host, "fp.mp4")
	s.scan(ctx, box)
	v := s.video(ctx, box+"/fp.mp4")
	fileID := v.PrimaryFile().ID
	if n := must(c.SetFingerprints(ctx, fileID, []Fingerprint{{Type: "md5", Value: "00000000000000000000000000000000"}}))(t); n != 1 {
		t.Errorf("set fingerprints = %d", n)
	}
	if got := must(c.GetVideo(ctx, v.ID))(t); got.PrimaryFile().Fingerprint("md5") != "00000000000000000000000000000000" {
		t.Errorf("md5 after set = %q", got.PrimaryFile().Fingerprint("md5"))
	}
}
