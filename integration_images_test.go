//go:build integration || integration_rw

package cove

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// file writes a scratch file, dated a minute back as clip's are, and returns
// its path in Cove.
func (s *scratch) file(name string, b []byte) string {
	s.t.Helper()
	path := filepath.Join(s.host, name)
	noErr(s.t, os.WriteFile(path, b, 0o666))
	old := time.Now().Add(-time.Minute)
	noErr(s.t, os.Chtimes(path, old, old))
	return s.box + "/" + name
}

// noiseJPEG is a picture no other test has the bytes of.
func noiseJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	_, _ = rand.Read(img.Pix)
	var b bytes.Buffer
	noErr(t, jpeg.Encode(&b, img, nil))
	return b.Bytes()
}

func (s *scratch) image(ctx context.Context, name string) *Image {
	s.t.Helper()
	im := must(s.c.CreateImageFromFile(ctx, s.file(name, noiseJPEG(s.t))))(s.t)
	s.t.Cleanup(func() { _ = s.c.DeleteImage(context.Background(), im.ID, MediaDeletion{Generated: true}) })
	return im
}

// itLikes runs the like calls on an item with none and leaves it with none.
func itLikes(t *testing.T, c *Client, kind Kind, id int) {
	t.Helper()
	ctx := context.Background()
	past := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Second)
	if n := must(c.AddLikeAt(ctx, kind, id, past))(t); n != 1 {
		t.Errorf("%s: likes after a past one = %d", kind, n)
	}
	if n := must(c.AddLike(ctx, kind, id))(t); n != 2 {
		t.Errorf("%s: likes = %d, want 2", kind, n)
	}
	if h := must(c.History(ctx, kind, id))(t); len(h.Likes) != 2 {
		t.Errorf("%s: history = %+v", kind, h)
	}
	noErr(t, c.RemoveLikeAt(ctx, kind, id, past))
	noErr(t, c.RemoveLike(ctx, kind, id))
	_ = must(c.AddLike(ctx, kind, id))(t)
	noErr(t, c.ResetLikes(ctx, kind, id))
	if h := must(c.History(ctx, kind, id))(t); len(h.Likes) != 0 {
		t.Errorf("%s: likes after a reset = %v", kind, h.Likes)
	}
}

func waitJob(t *testing.T, c *Client, id string, err error) {
	t.Helper()
	noErr(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := c.WaitJob(ctx, id, pollEvery); err != nil {
		t.Fatal(err)
	}
}

// itCustomFields checks what docs/usage.md warns of: an update replaces them all.
func itCustomFields(t *testing.T, c *Client, imageID int) {
	t.Helper()
	ctx := context.Background()
	a, b := "ita"+randHex(3), "itb"+randHex(3)
	for _, k := range []string{a, b} {
		f := must(c.CreateCustomField(ctx, CustomFieldCreate{Key: k, Label: k, Type: "text", EntityTypes: []string{"image"}}))(t)
		t.Cleanup(func() { _ = c.DeleteCustomField(context.Background(), f.ID) })
	}
	_ = must(c.UpdateImage(ctx, imageID, ImageUpdate{CustomFields: map[string]any{a: "1", b: "2"}}))(t)
	if got := must(c.UpdateImage(ctx, imageID, ImageUpdate{CustomFields: map[string]any{a: "3"}}))(t).CustomFields; got[a] != "3" || len(got) != 1 {
		t.Errorf("custom fields after naming one = %v", got)
	}
}

func TestIntegrationImages(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })
	perf := must(c.CreatePerformer(ctx, PerformerCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), perf.ID) })
	group := must(c.CreateGroup(ctx, GroupCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), group.ID) })

	im := s.image(ctx, "a.jpg")
	if len(im.Files) != 1 || im.Files[0].Width != 64 || im.Files[0].Height != 48 || im.Files[0].Path != s.box+"/a.jpg" {
		t.Fatalf("imported image = %+v", im)
	}
	u := must(c.UpdateImage(ctx, im.ID, ImageUpdate{Title: ptr(name), Code: ptr("C"), Details: ptr("D"), Photographer: ptr("P"), Date: ptr("2026-03"),
		StudioID: &studio.ID, Rating: ptr(80), Organized: ptr(true), URLs: []string{"https://i.test/1"}, TagIDs: []int{tag.ID}, PerformerIDs: []int{perf.ID},
		Groups: []VideoGroupMember{{GroupID: group.ID}}}))(t)
	if *u.Title != name || *u.Date != "2026-03" || *u.StudioID != studio.ID || !u.Organized || len(u.Tags) != 1 || len(u.Performers) != 1 || len(u.Groups) != 1 {
		t.Errorf("updated image = %+v", u)
	}
	if e := must(c.Engagement(ctx, KindImage, im.ID))(t); e.Rating == nil || *e.Rating != 80 {
		t.Errorf("image rating = %+v", e)
	}
	f := ImageFilter{PathIncludes: s.box, TitleIncludes: name, StudioIDs: []int{studio.ID}, PerformerIDs: []int{perf.ID}, TagIDs: []int{tag.ID}}
	if its, total, err := c.FindImages(ctx, f, ListOptions{PerPage: 10}); err != nil || total != 1 || its[0].ID != im.ID || !slices.Equal(its[0].TagIDs, []int{tag.ID}) {
		t.Errorf("FindImages = %+v, %d, %v", its, total, err)
	}
	if ids := must(c.FindImageIDs(ctx, f))(t); !slices.Equal(ids, []int{im.ID}) {
		t.Errorf("FindImageIDs = %v", ids)
	}
	if tot := must(c.ImageTotals(ctx, f))(t); tot.Count != 1 || tot.FileSize != im.Files[0].Size {
		t.Errorf("ImageTotals = %+v", tot)
	}
	itCustomFields(t, c, im.ID)
	cl := must(c.ClearImageFields(ctx, im.ID, imageClearable...))(t)
	if cl.Title != nil || cl.Code != nil || cl.Details != nil || cl.Photographer != nil || cl.Date != nil || cl.StudioID != nil {
		t.Errorf("cleared image = %+v", cl)
	}
	itLikes(t, c, KindImage, im.ID)

	rec := must(c.CreateImage(ctx, ImageCreate{Title: name + " record", TagIDs: []int{tag.ID}, Code: "R"}))(t)
	t.Cleanup(func() { _ = c.DeleteImage(context.Background(), rec.ID, MediaDeletion{}) })
	_ = must(c.BulkUpdateImages(ctx, []int{im.ID, rec.ID}, ImageBulkUpdate{Details: ptr("bulk"), TagIDs: []int{tag.ID}, TagMode: BulkRemove, Clear: []ImageField{ImageFieldCode}}))(t)
	if got := must(c.GetImage(ctx, rec.ID))(t); *got.Details != "bulk" || got.Code != nil || len(got.Tags) != 0 {
		t.Errorf("bulk-updated image = %+v", got)
	}
	if n := must(c.BulkUpdateImages(ctx, []int{im.ID, 1 << 30}, ImageBulkUpdate{TagIDs: []int{tag.ID}}))(t); n != 1 {
		t.Errorf("bulk update of one image and a missing one = %d", n)
	}
	if n := must(c.BulkUpdateImages(ctx, []int{im.ID}, ImageBulkUpdate{TagIDs: []int{}}))(t); n != 1 {
		t.Errorf("bulk update = %d", n)
	}
	if got := must(c.GetImage(ctx, im.ID))(t); len(got.Tags) != 1 {
		t.Errorf("tags after a bulk update with no mode = %+v, want them added to", got.Tags)
	}
	job, err := c.RescanImage(ctx, im.ID)
	waitJob(t, c, job, err)
	job, err = c.DeleteImages(ctx, []int{rec.ID}, MediaDeletion{})
	waitJob(t, c, job, err)
	noErr(t, c.DeleteImage(ctx, im.ID, MediaDeletion{Files: true, Generated: true}))
	goneFromDisk(t, filepath.Join(s.host, "a.jpg"))
	for _, id := range []int{im.ID, rec.ID} {
		if _, err := c.GetImage(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleted image %d = %v", id, err)
		}
	}
}
