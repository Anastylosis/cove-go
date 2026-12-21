//go:build integration || integration_rw

package cove

import (
	"context"
	"slices"
	"testing"
)

func TestIntegrationListsAndBulkDeletes(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	perf := must(c.CreatePerformer(ctx, PerformerCreate{Name: name, TagIDs: []int{tag.ID}}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), perf.ID) })
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name, TagIDs: []int{tag.ID}}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })

	if xs, n, err := c.FindTags(ctx, TagFilter{NameIncludes: name}, 1, 10); err != nil || n != 1 || xs[0].ID != tag.ID {
		t.Errorf("FindTags = %+v, %d, %v", xs, n, err)
	}
	if xs, n, err := c.FindPerformers(ctx, PerformerFilter{NameIncludes: name, TagIDs: []int{tag.ID}}, 1, 10); err != nil || n != 1 || xs[0].ID != perf.ID {
		t.Errorf("FindPerformers = %+v, %d, %v", xs, n, err)
	}
	if xs, n, err := c.FindStudios(ctx, StudioFilter{TagIDs: []int{tag.ID}}, 1, 10); err != nil || n != 1 || xs[0].ID != studio.ID {
		t.Errorf("FindStudios = %+v, %d, %v", xs, n, err)
	}
	if xs := must(c.FindAllTags(ctx, TagFilter{}))(t); !slices.ContainsFunc(xs, func(x Tag) bool { return x.ID == tag.ID }) {
		t.Error("FindAllTags lacks the tag")
	}

	job, err := c.DeletePerformers(ctx, []int{perf.ID})
	waitJob(t, c, job, err)
	job, err = c.DeleteStudios(ctx, []int{studio.ID})
	waitJob(t, c, job, err)
	if xs := must(c.FindAllPerformers(ctx, PerformerFilter{NameIncludes: name}))(t); len(xs) != 0 {
		t.Errorf("performers after a bulk delete = %+v", xs)
	}
	if xs := must(c.FindAllStudios(ctx, StudioFilter{NameIncludes: name}))(t); len(xs) != 0 {
		t.Errorf("studios after a bulk delete = %+v", xs)
	}
}

func TestIntegrationAllOfEachKind(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	im := s.image(ctx, "all.jpg")
	au := must(c.CreateAudioFromFile(ctx, s.file("all.wav", noiseWAV())))(t)
	t.Cleanup(func() { _ = c.DeleteAudio(context.Background(), au.ID, MediaDeletion{Files: true}) })
	tx := must(c.CreateTextFromFile(ctx, s.file("all.txt", []byte("all"))))(t)
	t.Cleanup(func() { _ = c.DeleteText(context.Background(), tx.ID, MediaDeletion{Files: true}) })
	name := "cove-go-it-" + randHex(3)
	ga := must(c.CreateGallery(ctx, GalleryCreate{Title: name}))(t)
	t.Cleanup(func() { _ = c.DeleteGallery(context.Background(), ga.ID) })
	gr := must(c.CreateGroup(ctx, GroupCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), gr.ID) })

	// The same file again gives the item it already has.
	if again := must(c.CreateImageFromFile(ctx, s.box+"/all.jpg"))(t); again.ID != im.ID {
		t.Errorf("importing a known file = image %d, want %d", again.ID, im.ID)
	}
	if xs := must(c.FindAllImages(ctx, ImageFilter{PathIncludes: s.box}))(t); len(xs) != 1 || xs[0].ID != im.ID {
		t.Errorf("FindAllImages = %+v", xs)
	}
	if xs := must(c.FindAllAudios(ctx, AudioFilter{PathIncludes: s.box}))(t); len(xs) != 1 || xs[0].ID != au.ID {
		t.Errorf("FindAllAudios = %+v", xs)
	}
	if xs := must(c.FindAllTexts(ctx, TextFilter{PathIncludes: s.box}))(t); len(xs) != 1 || xs[0].ID != tx.ID {
		t.Errorf("FindAllTexts = %+v", xs)
	}
	if xs := must(c.FindAllGalleries(ctx, GalleryFilter{TitleIncludes: name}))(t); len(xs) != 1 || xs[0].ID != ga.ID {
		t.Errorf("FindAllGalleries = %+v", xs)
	}
	if xs := must(c.FindAllGroups(ctx, GroupFilter{NameIncludes: name}))(t); len(xs) != 1 || xs[0].ID != gr.ID {
		t.Errorf("FindAllGroups = %+v", xs)
	}

	job, err := c.StartGenerate(ctx, GenerateOptions{ImageIDs: []int{im.ID}, ImagePhashes: true, ImageThumbnails: true})
	waitJob(t, c, job, err)
}
