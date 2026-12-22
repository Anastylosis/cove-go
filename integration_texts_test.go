//go:build integration || integration_rw

package cove

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestIntegrationTexts(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	name := "cove-go-it-" + randHex(3)
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })

	body := "three words " + name
	x := must(c.CreateTextFromFile(ctx, s.file("a.txt", []byte(body))))(t)
	t.Cleanup(func() { _ = c.DeleteText(context.Background(), x.ID, MediaDeletion{Generated: true}) })
	if len(x.Files) != 1 || x.Files[0].WordCount == nil || *x.Files[0].WordCount != 3 {
		t.Fatalf("imported text = %+v", x)
	}
	if b := must(c.ReadText(ctx, x.ID))(t); string(b) != body {
		t.Errorf("ReadText = %q", b)
	}
	if tc := must(c.TextContent(ctx, x.ID))(t); !strings.Contains(tc.Content, name) || tc.Format == "" || tc.RenderMode == "" {
		t.Errorf("TextContent = %+v", tc)
	}
	u := must(c.UpdateText(ctx, x.ID, TextUpdate{Title: ptr(name), Code: ptr("C"), Details: ptr("D"), Date: ptr("2026"), StudioID: &studio.ID, Organized: ptr(true)}))(t)
	if *u.Title != name || *u.Date != "2026" || *u.StudioID != studio.ID || !u.Organized {
		t.Errorf("updated text = %+v", u)
	}
	f := TextFilter{PathIncludes: s.box, TitleIncludes: name, StudioIDs: []int{studio.ID}}
	if xs, total, err := c.FindTexts(ctx, f, ListOptions{PerPage: 10}); err != nil || total != 1 || xs[0].ID != x.ID {
		t.Errorf("FindTexts = %+v, %d, %v", xs, total, err)
	}
	if got := must(c.FindTextByPath(ctx, s.box+"/a.txt"))(t); got.ID != x.ID {
		t.Errorf("FindTextByPath = %d, want %d", got.ID, x.ID)
	}
	if tot := must(c.TextTotals(ctx, f))(t); tot.Count != 1 || tot.FileSize != int64(len(body)) {
		t.Errorf("TextTotals = %+v", tot)
	}
	noErr(t, c.SetEntityImage(ctx, KindText, x.ID, bytes.NewReader(tinyJPEG(t)), "image/jpeg"))
	if img, _, err := c.EntityImage(ctx, KindText, x.ID, 0); err != nil || len(img) == 0 {
		t.Errorf("text image = %d bytes, %v", len(img), err)
	}
	noErr(t, c.DeleteEntityImage(ctx, KindText, x.ID))
	itLikes(t, c, KindText, x.ID)

	rec := must(c.CreateText(ctx, TextCreate{Title: name + " record", Code: "R"}))(t)
	t.Cleanup(func() { _ = c.DeleteText(context.Background(), rec.ID, MediaDeletion{}) })
	_ = must(c.BulkUpdateTexts(ctx, []int{rec.ID}, TextBulkUpdate{Details: ptr("bulk"), Clear: []TextField{TextFieldCode}}))(t)
	if got := must(c.GetText(ctx, rec.ID))(t); *got.Details != "bulk" || got.Code != nil {
		t.Errorf("bulk-updated text = %+v", got)
	}
	cl := must(c.ClearTextFields(ctx, x.ID, textClearable...))(t)
	if cl.Title != nil || cl.Code != nil || cl.Details != nil || cl.Date != nil || cl.StudioID != nil {
		t.Errorf("cleared text = %+v", cl)
	}
	job, err := c.RescanText(ctx, x.ID)
	waitJob(t, c, job, err)
	job, err = c.DeleteTexts(ctx, []int{rec.ID}, MediaDeletion{})
	waitJob(t, c, job, err)
	noErr(t, c.DeleteText(ctx, x.ID, MediaDeletion{Files: true, Generated: true}))
	goneFromDisk(t, filepath.Join(s.host, "a.txt"))
	for _, id := range []int{x.ID, rec.ID} {
		if _, err := c.GetText(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleted text %d = %v", id, err)
		}
	}
}
