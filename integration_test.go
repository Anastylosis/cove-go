//go:build integration || integration_rw

package cove

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Two suites; see docs/testing.md. -tags integration only reads and runs
// against any Cove. -tags integration_rw adds the tests that write, and they
// refuse to run anywhere but the rig in dev/.
func client(t *testing.T) *Client {
	t.Helper()
	url := os.Getenv("COVE_URL")
	if url == "" {
		url = "http://localhost:5074"
	}
	return NewClient(url, WithAPIToken(os.Getenv("COVE_API_TOKEN")))
}

// rigVideos returns the instance's first n videos, in Cove's stable order,
// so the suite runs against whatever library the rig holds.
func rigVideos(t *testing.T, c *Client, n int) []Video {
	t.Helper()
	vs, _, err := c.FindVideos(context.Background(), VideoFilter{}, ListOptions{PerPage: n})
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) < n {
		t.Fatalf("rig has %d videos, the suite needs %d", len(vs), n)
	}
	return vs
}

var (
	rigOnce sync.Once
	rigErr  error
)

// writeClient returns a client for a test that writes, after making sure
// the server is the rig: COVE_RIG=1 and exactly the rig's two libraries.
func writeClient(t *testing.T) *Client {
	t.Helper()
	if !rigWrites {
		t.Skip("writes to the server: build with -tags integration_rw")
	}
	c := client(t)
	rigOnce.Do(func() { rigErr = checkRig(c) })
	if rigErr != nil {
		t.Fatal(rigErr)
	}
	return c
}

func checkRig(c *Client) error {
	if os.Getenv("COVE_RIG") != "1" {
		return errors.New("integration_rw writes to the server: set COVE_RIG=1, and only against the rig in dev/")
	}
	roots, err := c.LibraryFolders(context.Background(), "")
	if err != nil {
		return fmt.Errorf("checking for the rig: %w", err)
	}
	var paths []string
	for _, r := range roots {
		paths = append(paths, r.Path)
	}
	slices.Sort(paths)
	if !slices.Equal(paths, []string{"/media", "/scratch"}) {
		return fmt.Errorf("not the rig: library roots are %q, want exactly /media and /scratch", paths)
	}
	// Another server may have such folders, but not the token dev/reset.sh makes.
	tokens, err := c.APITokens(context.Background())
	if err != nil {
		return fmt.Errorf("checking for the rig: %w", err)
	}
	if !slices.ContainsFunc(tokens, func(t APIToken) bool { return t.Name == "cove-go-dev" }) {
		return errors.New("not the rig: no API token named cove-go-dev; run dev/reset.sh")
	}
	return nil
}

func TestIntegrationStatus(t *testing.T) {
	s, err := client(t).Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := cmp.Or(os.Getenv("RIG_VERSION"), TestedCoveVersion); s.Version != want {
		t.Errorf("server is Cove %s, want %s", s.Version, want)
	}
}

func TestIntegrationFindByPathAndFingerprint(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	path := rigVideos(t, c, 1)[0].PrimaryFile().Path
	v, err := c.FindVideoByPath(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	full, err := c.GetVideo(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	oshash := full.PrimaryFile().Fingerprint("oshash")
	if oshash == "" {
		t.Fatal("GetVideo returned no oshash")
	}
	vs, err := c.FindVideosByFingerprint(ctx, "oshash", oshash)
	if err != nil {
		t.Fatal(err)
	}
	// Byte-identical files are separate videos, so others may match too.
	if !slices.ContainsFunc(vs, func(x Video) bool { return x.ID == v.ID }) {
		t.Errorf("fingerprint lookup = %+v, want it to include video %d", vs, v.ID)
	}
}

func TestIntegrationFilterCriteria(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	path := rigVideos(t, c, 1)[0].PrimaryFile().Path
	exact := map[string]any{"pathCriterion": map[string]any{"value": path, "modifier": "equals"}}
	vs, _, err := c.FindVideos(ctx, VideoFilter{Criteria: exact}, ListOptions{PerPage: 10})
	if err != nil || len(vs) == 0 || vs[0].PrimaryFile().Path != path {
		t.Errorf("Criteria pathCriterion equals = %d videos, %v", len(vs), err)
	}
	// The passthrough replaces the typed field that sends the same criterion.
	vs, _, err = c.FindVideos(ctx, VideoFilter{PathIncludes: "no-such-folder-cove-go", Criteria: exact}, ListOptions{PerPage: 10})
	if err != nil || len(vs) == 0 {
		t.Errorf("Criteria over PathIncludes = %d videos, %v", len(vs), err)
	}
	none := map[string]any{"durationCriterion": map[string]any{"value": 100000, "modifier": "greaterThan"}}
	if vs, _, err := c.FindVideos(ctx, VideoFilter{Criteria: none}, ListOptions{PerPage: 10}); err != nil || len(vs) != 0 {
		t.Errorf("duration > 100000 s = %d videos, %v", len(vs), err)
	}
}

func TestIntegrationFindAllVideos(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	var calls int
	all, err := c.FindAllVideos(ctx, VideoFilter{}, func(done, total int) { calls++ })
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 || calls == 0 {
		t.Fatalf("got %d videos, %d progress calls", len(all), calls)
	}
	_, total, err := c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 1})
	if err != nil || total != len(all) {
		t.Errorf("FindVideos total = %d, %v; FindAllVideos = %d", total, err, len(all))
	}
	ext := filepath.Ext(all[0].PrimaryFile().Path)
	same, err := c.FindAllVideos(ctx, VideoFilter{PathIncludes: strings.ToUpper(ext)}, nil)
	if err != nil || len(same) == 0 {
		t.Errorf("PathIncludes %s = %d, %v", strings.ToUpper(ext), len(same), err)
	}
	for _, v := range same {
		if !strings.Contains(strings.ToLower(v.PrimaryFile().Path), strings.ToLower(ext)) {
			t.Errorf("PathIncludes matched %s", v.PrimaryFile().Path)
		}
	}
	if _, err := c.TagNames(ctx); err != nil {
		t.Error(err)
	}
}

func TestIntegrationNotFound(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	if _, err := c.FindVideoByPath(ctx, "/media/no-such-file.mp4"); !errors.Is(err, ErrNotFound) {
		t.Errorf("FindVideoByPath missing = %v, want ErrNotFound", err)
	}
	if _, err := c.GetVideo(ctx, 999999); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetVideo missing = %v, want ErrNotFound", err)
	}
	if _, err := c.FindTagByName(ctx, "cove-go-it-no-such-tag"); !errors.Is(err, ErrNotFound) {
		t.Errorf("FindTagByName missing = %v, want ErrNotFound", err)
	}
}

func TestIntegrationBadToken(t *testing.T) {
	c := NewClient(client(t).baseURL, WithAPIToken("wrong-token-value"))
	_, err := c.GetVideo(context.Background(), 1)
	var he *HTTPError
	if !errors.As(err, &he) || he.StatusCode != 401 || he.Code != "UNAUTHORIZED" {
		t.Fatalf("bad token = %v, want 401 UNAUTHORIZED", err)
	}
}

// A GET straight after a PUT must see the write despite Cove's output cache.
func TestIntegrationReadAfterWrite(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	v := rigVideos(t, c, 1)[0]
	if _, err := c.GetVideo(ctx, v.ID); err != nil { // warm the cache
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.do(ctx, http.MethodPut, fmt.Sprintf("/api/videos/%d", v.ID), map[string]any{"code": ""}, nil)
	})
	for i := range 3 {
		want := fmt.Sprintf("cove-go-it-%d", i)
		if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/videos/%d", v.ID), map[string]any{"code": want}, nil); err != nil {
			t.Fatal(err)
		}
		got, err := c.GetVideo(ctx, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Code == nil || *got.Code != want {
			t.Fatalf("read after write = %v, want %s", got.Code, want)
		}
	}
}

func TestIntegrationEntityLookups(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	create := func(path string, body any) int {
		var out struct {
			ID int `json:"id"`
		}
		if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
		t.Cleanup(func() { _ = c.do(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", path, out.ID), nil, nil) })
		return out.ID
	}
	tagID := create("/api/tags", TagCreate{Name: "cove-go-it Tag", Aliases: []string{"cove-go-it-tag-alias"}})
	create("/api/tags", TagCreate{Name: "cove-go-it Tag Longer"})
	perfID := create("/api/performers", PerformerCreate{Name: "cove-go-it Perf"})
	create("/api/performers", PerformerCreate{Name: "cove-go-it Perf", Disambiguation: "other"})
	studioID := create("/api/studios", StudioCreate{Name: "cove-go-it Studio", Aliases: []string{"cove-go-it-studio-alias"}})

	if tg, err := c.FindTagByName(ctx, "COVE-GO-IT TAG"); err != nil || tg.ID != tagID {
		t.Errorf("FindTagByName = %+v, %v", tg, err)
	}
	if tg, err := c.FindTagByAlias(ctx, "cove-go-it-tag-alias"); err != nil || tg.ID != tagID {
		t.Errorf("FindTagByAlias = %+v, %v", tg, err)
	}
	// Postgres LIKE would treat a backslash as an escape; Cove's lookup does
	// not, which this pins.
	bsID := create("/api/tags", TagCreate{Name: `cove-go-it AC\DC\`})
	if tg, err := c.FindTagByName(ctx, `cove-go-it ac\dc\`); err != nil || tg.ID != bsID {
		t.Errorf("FindTagByName with backslashes = %+v, %v", tg, err)
	}
	if p, err := c.FindPerformerByName(ctx, "cove-go-it perf"); err != nil || p.ID != perfID {
		t.Errorf("FindPerformerByName = %+v, %v", p, err)
	}
	if ps, err := c.FindPerformersByName(ctx, "cove-go-it Perf"); err != nil || len(ps) != 2 {
		t.Errorf("FindPerformersByName = %d, %v", len(ps), err)
	}
	if s, err := c.FindStudioByName(ctx, "cove-go-it studio"); err != nil || s.ID != studioID {
		t.Errorf("FindStudioByName = %+v, %v", s, err)
	}
	if s, err := c.FindStudioByAlias(ctx, "COVE-GO-IT-STUDIO-ALIAS"); err != nil || s.ID != studioID {
		t.Errorf("FindStudioByAlias = %+v, %v", s, err)
	}
	if tg, err := c.GetTag(ctx, tagID); err != nil || tg.Aliases[0] != "cove-go-it-tag-alias" {
		t.Errorf("GetTag = %+v, %v", tg, err)
	}
	lookup, err := c.TagNames(ctx)
	if err != nil || lookup[tagID] != "cove-go-it Tag" {
		t.Errorf("TagNames[%d] = %q, %v", tagID, lookup[tagID], err)
	}
	err = c.do(ctx, http.MethodPost, "/api/studios", StudioCreate{Name: "COVE-GO-IT STUDIO"}, nil)
	var he *HTTPError
	if !errors.Is(err, ErrConflict) || !errors.As(err, &he) || he.Code != "STUDIO_NAME_CONFLICT" {
		t.Errorf("duplicate studio = %v, want ErrConflict STUDIO_NAME_CONFLICT", err)
	}
}

// must(call())(t) fails the test on call's error and returns its value.
func TestIntegrationWrites(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	id := rigVideos(t, c, 2)[1].ID
	t.Cleanup(func() {
		_, _ = c.ClearVideoFields(ctx, id, FieldTitle, FieldCode, FieldDetails, FieldDirector, FieldDate, FieldStudio, FieldProductionDate, FieldCaptions, FieldVR)
		_, _ = c.UpdateVideo(ctx, id, VideoUpdate{Organized: new(bool), IsVR: new(bool), TagIDs: []int{}})
		_ = c.DeleteEntityImage(ctx, KindVideo, id)
		_, _ = c.ClearRating(ctx, KindVideo, id, "")
	})

	tag := must(c.CreateTag(ctx, TagCreate{Name: "cove-go-it W Tag"}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(ctx, tag.ID) })
	perf := must(c.CreatePerformer(ctx, PerformerCreate{Name: "cove-go-it W Perf"}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(ctx, perf.ID) })
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: "cove-go-it W Studio"}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(ctx, studio.ID) })
	if _, err := c.CreateTag(ctx, TagCreate{Name: "COVE-GO-IT W TAG"}); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate tag = %v, want ErrConflict", err)
	}

	itScalars(t, c, id, studio.ID)
	itFullUpdate(t, c, id, tag.ID)
	itLists(t, c, id, tag.ID, perf.ID, studio.ID)
	itCover(t, c, id)

	if err := c.DeleteTag(ctx, tag.ID); err != nil {
		t.Error(err)
	}
	if _, err := c.GetTag(ctx, tag.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted tag = %v, want ErrNotFound", err)
	}
}

func itScalars(t *testing.T, c *Client, id, studioID int) {
	ctx := context.Background()
	title, details, date, yes := "cove-go-it title", "cove-go-it details", "2023-05-06", true
	got := must(c.UpdateVideo(ctx, id, VideoUpdate{Title: &title, Details: &details, Date: &date, StudioID: &studioID, Organized: &yes}))(t)
	if *got.Title != title || *got.Date != date || *got.StudioID != studioID || !got.Organized {
		t.Errorf("UpdateVideo = %+v", got)
	}
	// Only the named field changes.
	code := "cove-go-it-code"
	got = must(c.UpdateVideo(ctx, id, VideoUpdate{Code: &code}))(t)
	if *got.Title != title || *got.Code != code {
		t.Errorf("partial update = %+v", got)
	}
}

func itFullUpdate(t *testing.T, c *Client, id, tagID int) {
	ctx := context.Background()
	prod, capt, rating, yes := "2022-03", "cove-go-it captions", 80, true
	vr := VideoVR{Projection: "equirectangular", FieldOfView: 180, StereoMode: "sideBySide"}
	got := must(c.UpdateVideo(ctx, id, VideoUpdate{
		ProductionDate: &prod, Captions: &capt, Rating: &rating, IsVR: &yes, VR: &vr, TagIDs: []int{tagID},
	}))(t)
	if got.ProductionDate == nil || *got.ProductionDate != prod || got.Captions == nil || *got.Captions != capt ||
		!got.IsVR || got.VR == nil || got.VR.Projection != vr.Projection || got.VR.FieldOfView != 180 ||
		len(got.Tags) != 1 || got.Tags[0].ID != tagID {
		t.Errorf("full update = %+v (vr %+v)", got, got.VR)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.Before(got.CreatedAt) {
		t.Errorf("timestamps %v %v", got.CreatedAt, got.UpdatedAt)
	}
	// An empty list empties; a nil one leaves.
	got = must(c.UpdateVideo(ctx, id, VideoUpdate{URLs: []string{"https://example.com/full"}}))(t)
	if len(got.Tags) != 1 || len(got.URLs) != 1 {
		t.Errorf("nil TagIDs disturbed tags: %+v, urls %v", got.Tags, got.URLs)
	}
	got = must(c.UpdateVideo(ctx, id, VideoUpdate{TagIDs: []int{}, URLs: []string{}}))(t)
	if len(got.Tags) != 0 || len(got.URLs) != 0 {
		t.Errorf("empty lists = tags %+v urls %v", got.Tags, got.URLs)
	}
	got = must(c.ClearVideoFields(ctx, id, FieldProductionDate, FieldCaptions, FieldVR))(t)
	if got.ProductionDate != nil || got.Captions != nil || (got.VR != nil && !got.VR.Inferred) {
		t.Errorf("cleared = production %v captions %v vr %+v", got.ProductionDate, got.Captions, got.VR)
	}
}

func itLists(t *testing.T, c *Client, id, tagID, perfID, studioID int) {
	ctx := context.Background()
	noErr(t, c.AddVideoTags(ctx, id, tagID))
	noErr(t, c.AddVideoPerformers(ctx, id, perfID))
	noErr(t, c.AddVideoURLs(ctx, id, "https://example.com/a", "https://example.com/b"))
	got := must(c.GetVideo(ctx, id))(t)
	if len(got.Tags) != 1 || got.Tags[0].ID != tagID || len(got.Performers) != 1 || len(got.URLs) != 2 {
		t.Errorf("after adds: tags %+v performers %+v urls %v", got.Tags, got.Performers, got.URLs)
	}
	if got.StudioID == nil || *got.StudioID != studioID {
		t.Errorf("tag add disturbed studio: %v", got.StudioID)
	}

	noErr(t, c.RemoveVideoTags(ctx, id, tagID))
	noErr(t, c.RemoveVideoPerformers(ctx, id, perfID))
	noErr(t, c.RemoveVideoURLs(ctx, id, "https://example.com/a", "https://example.com/b"))
	got = must(c.ClearVideoFields(ctx, id, FieldTitle, FieldCode, FieldDetails, FieldDate, FieldStudio))(t)
	if got.Title != nil || got.Code != nil || got.Details != nil || got.Date != nil || got.StudioID != nil {
		t.Errorf("after clear = %+v", got)
	}
	got = must(c.GetVideo(ctx, id))(t)
	if len(got.Tags) != 0 || len(got.Performers) != 0 || len(got.URLs) != 0 {
		t.Errorf("after removes: %+v", got)
	}
}

func itCover(t *testing.T, c *Client, id int) {
	ctx := context.Background()
	noErr(t, c.SetEntityImage(ctx, KindVideo, id, bytes.NewReader(tinyJPEG(t)), "image/jpeg"))
	got := must(c.GetVideo(ctx, id))(t)
	if got.ImagePath == nil || strings.Contains(*got.ImagePath, "access_token") {
		t.Errorf("after cover: %v", got.ImagePath)
	}
	if err := c.DeleteEntityImage(ctx, KindVideo, id); err != nil {
		t.Error(err)
	}
}

func tinyJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 9))
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestIntegrationServerReads(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	noErr(t, c.Health(ctx))
	if b := must(c.BootstrapStatus(ctx))(t); !b.OwnerExists {
		t.Errorf("bootstrap status = %+v", b)
	}
	me := must(c.Me(ctx))(t)
	if me.User.Username == "" || len(me.Permissions) == 0 {
		t.Errorf("me = %+v", me)
	}
	if r := must(c.Search(ctx, "x", 3))(t); len(r.Groups) != 0 {
		t.Errorf("a one-letter search found %+v", r.Groups)
	}
	if _, err := c.Search(ctx, "clip", 3); err != nil {
		t.Error(err)
	}
	if logs := must(c.Logs(ctx, "", 5))(t); len(logs) > 5 {
		t.Errorf("%d log lines, asked for 5", len(logs))
	}
	infos := must(c.Logs(ctx, LogInfo, 5))(t)
	if len(infos) == 0 {
		t.Error("no line of severity Info")
	}
	for _, l := range infos {
		if l.Level != LogInfo {
			t.Errorf("asked for Info, got %s", l.Level)
		}
	}
}
