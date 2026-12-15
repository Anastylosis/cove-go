//go:build integration

package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

// Runs against the rig in dev/: `set -a; . dev/credentials.env; set +a;
// go test -tags integration`. Read-only unless COVE_IT_WRITE=1, which lets
// tests create (and then delete) cove-go-it-* entities and touch video
// fields they restore. Never point a write run at a real library.
func client(t *testing.T) *Client {
	t.Helper()
	url := os.Getenv("COVE_URL")
	if url == "" {
		url = "http://localhost:5074"
	}
	return NewClient(url, WithAPIToken(os.Getenv("COVE_API_TOKEN")))
}

func writeClient(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("COVE_IT_WRITE") != "1" {
		t.Skip("set COVE_IT_WRITE=1 to run tests that write to the rig")
	}
	return client(t)
}

func TestIntegrationStatus(t *testing.T) {
	s, err := client(t).Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != TestedCoveVersion {
		t.Errorf("server is Cove %s, package is tested against %s", s.Version, TestedCoveVersion)
	}
}

func TestIntegrationFindByPathAndFingerprint(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	v, err := c.FindVideoByPath(ctx, "/media/1000074237.mp4")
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
	if len(vs) != 1 || vs[0].ID != v.ID {
		t.Errorf("fingerprint lookup = %+v, want video %d", vs, v.ID)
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
	_, total, err := c.FindVideos(ctx, VideoFilter{}, 1, 1)
	if err != nil || total != len(all) {
		t.Errorf("FindVideos total = %d, %v; FindAllVideos = %d", total, err, len(all))
	}
	wmv, err := c.FindAllVideos(ctx, VideoFilter{PathIncludes: ".WMV"}, nil)
	if err != nil || len(wmv) == 0 {
		t.Errorf("PathIncludes .WMV = %d, %v", len(wmv), err)
	}
	for _, v := range wmv {
		if !strings.HasSuffix(strings.ToLower(v.PrimaryFile().Path), ".wmv") {
			t.Errorf("PathIncludes matched %s", v.PrimaryFile().Path)
		}
	}
	if _, err := c.TagLookup(ctx); err != nil {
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
	v, err := c.FindVideoByPath(ctx, "/media/1000074237.mp4")
	if err != nil {
		t.Fatal(err)
	}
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
	create := func(path string, body map[string]any) int {
		var out struct {
			ID int `json:"id"`
		}
		if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
		t.Cleanup(func() { _ = c.do(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", path, out.ID), nil, nil) })
		return out.ID
	}
	tagID := create("/api/tags", map[string]any{"name": "cove-go-it Tag", "aliases": []string{"cove-go-it-tag-alias"}})
	create("/api/tags", map[string]any{"name": "cove-go-it Tag Longer"})
	perfID := create("/api/performers", map[string]any{"name": "cove-go-it Perf"})
	create("/api/performers", map[string]any{"name": "cove-go-it Perf", "disambiguation": "other"})
	studioID := create("/api/studios", map[string]any{"name": "cove-go-it Studio", "aliases": []string{"cove-go-it-studio-alias"}})

	if tg, err := c.FindTagByName(ctx, "COVE-GO-IT TAG"); err != nil || tg.ID != tagID {
		t.Errorf("FindTagByName = %+v, %v", tg, err)
	}
	if tg, err := c.FindTagByAlias(ctx, "cove-go-it-tag-alias"); err != nil || tg.ID != tagID {
		t.Errorf("FindTagByAlias = %+v, %v", tg, err)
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
	lookup, err := c.TagLookup(ctx)
	if err != nil || lookup[tagID] != "cove-go-it Tag" {
		t.Errorf("TagLookup[%d] = %q, %v", tagID, lookup[tagID], err)
	}
	err = c.do(ctx, http.MethodPost, "/api/studios", map[string]any{"name": "COVE-GO-IT STUDIO"}, nil)
	var he *HTTPError
	if !errors.Is(err, ErrConflict) || !errors.As(err, &he) || he.Code != "STUDIO_NAME_CONFLICT" {
		t.Errorf("duplicate studio = %v, want ErrConflict STUDIO_NAME_CONFLICT", err)
	}
}
