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

	if xs, n, err := c.FindTags(ctx, TagFilter{NameIncludes: name}, ListOptions{PerPage: 10}); err != nil || n != 1 || xs[0].ID != tag.ID {
		t.Errorf("FindTags = %+v, %d, %v", xs, n, err)
	}
	if xs, n, err := c.FindPerformers(ctx, PerformerFilter{NameIncludes: name, TagIDs: []int{tag.ID}}, ListOptions{PerPage: 10}); err != nil || n != 1 || xs[0].ID != perf.ID {
		t.Errorf("FindPerformers = %+v, %d, %v", xs, n, err)
	}
	if xs, n, err := c.FindStudios(ctx, StudioFilter{TagIDs: []int{tag.ID}}, ListOptions{PerPage: 10}); err != nil || n != 1 || xs[0].ID != studio.ID {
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

// Every find takes an order and a text search, and random pages do not repeat.
func TestIntegrationListOptions(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	var ids []int
	for _, n := range []string{" b", " c", " a"} {
		g := must(c.CreateTag(ctx, TagCreate{Name: name + n}))(t)
		t.Cleanup(func() { noErr(t, c.DeleteTag(ctx, g.ID)) })
		ids = append(ids, g.ID)
	}
	list := func(o ListOptions) (out []int) {
		xs, n, err := c.FindTags(ctx, TagFilter{NameIncludes: name}, o)
		noErr(t, err)
		if n != 3 {
			t.Errorf("%+v: %d match", o, n)
		}
		for _, x := range xs {
			out = append(out, x.ID)
		}
		return out
	}
	for _, w := range []struct {
		o    ListOptions
		want []int
	}{
		{ListOptions{}, ids},
		{ListOptions{Desc: true}, []int{ids[2], ids[1], ids[0]}},
		{ListOptions{Sort: "name"}, []int{ids[2], ids[0], ids[1]}},
		{ListOptions{Sort: "name", Desc: true, Page: 2, PerPage: 2}, []int{ids[2]}},
		{ListOptions{Query: name}, ids},
	} {
		if got := list(w.o); !slices.Equal(got, w.want) {
			t.Errorf("%+v = %v, want %v", w.o, got, w.want)
		}
	}
	var random []int
	for p := 1; p <= 3; p++ {
		random = append(random, list(ListOptions{Sort: "random", Seed: 42, Page: p, PerPage: 1})...)
	}
	slices.Sort(random)
	if want := slices.Sorted(slices.Values(ids)); !slices.Equal(random, want) {
		t.Errorf("random pages = %v, want %v", random, want)
	}
	const none = "no-such-text-cove-go"
	for kind, find := range map[Kind]func(ListOptions) (int, error){
		KindVideo: func(o ListOptions) (int, error) { _, n, err := c.FindVideos(ctx, VideoFilter{}, o); return n, err },
		KindPerformer: func(o ListOptions) (int, error) {
			_, n, err := c.FindPerformers(ctx, PerformerFilter{}, o)
			return n, err
		},
		KindStudio:  func(o ListOptions) (int, error) { _, n, err := c.FindStudios(ctx, StudioFilter{}, o); return n, err },
		KindGroup:   func(o ListOptions) (int, error) { _, n, err := c.FindGroups(ctx, GroupFilter{}, o); return n, err },
		KindImage:   func(o ListOptions) (int, error) { _, n, err := c.FindImages(ctx, ImageFilter{}, o); return n, err },
		KindGallery: func(o ListOptions) (int, error) { _, n, err := c.FindGalleries(ctx, GalleryFilter{}, o); return n, err },
		KindAudio:   func(o ListOptions) (int, error) { _, n, err := c.FindAudios(ctx, AudioFilter{}, o); return n, err },
		KindText:    func(o ListOptions) (int, error) { _, n, err := c.FindTexts(ctx, TextFilter{}, o); return n, err },
		KindSegment: func(o ListOptions) (int, error) { _, n, err := c.FindSegments(ctx, SegmentFilter{}, o); return n, err },
		KindFace:    func(o ListOptions) (int, error) { _, n, err := c.FindFaces(ctx, FaceFilter{}, o); return n, err },
		"with groups": func(o ListOptions) (int, error) {
			_, n, err := c.VideosWithGroups(ctx, VideoListFilter{}, o)
			return n, err
		},
	} {
		for _, o := range []ListOptions{{Query: none}, {Query: none, Sort: "relevance"}, {Query: none, Sort: "random", Seed: 3, Desc: true}} {
			if n, err := find(o); err != nil || n != 0 {
				t.Errorf("%s: %+v = %d, %v", kind, o, n, err)
			}
		}
	}
}

func TestIntegrationBulkUpdateVideos(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { noErr(t, c.DeleteTag(ctx, tag.ID)) })
	var ids []int
	for _, n := range []string{" a", " b"} {
		v := must(c.CreateVideo(ctx, VideoCreate{Title: name + n}))(t)
		t.Cleanup(func() { noErr(t, c.DeleteVideo(ctx, v.ID, VideoDeletion{})) })
		ids = append(ids, v.ID)
	}
	n := must(c.BulkUpdateVideos(ctx, append(ids, 99999999), VideoBulkUpdate{Code: ptr("C-1"), Date: ptr("2020-05"),
		Organized: ptr(true), Favorite: ptr(true), Rating: ptr(60), TagIDs: []int{tag.ID}, TagMode: BulkAdd}))(t)
	if n != 2 {
		t.Errorf("updated %d, want 2", n)
	}
	_ = must(c.BulkUpdateVideos(ctx, ids[:1], VideoBulkUpdate{Clear: []VideoField{FieldCode, FieldDate}, TagIDs: []int{tag.ID}, TagMode: BulkRemove}))(t)
	a, b := must(c.GetVideo(ctx, ids[0]))(t), must(c.GetVideo(ctx, ids[1]))(t)
	if a.Code != nil || a.Date != nil || !a.Organized || len(a.Tags) != 0 {
		t.Errorf("cleared video = %+v", a)
	}
	if b.Code == nil || *b.Code != "C-1" || b.Date == nil || *b.Date != "2020-05" || len(b.Tags) != 1 {
		t.Errorf("updated video = %+v", b)
	}
	if e := must(c.Engagement(ctx, KindVideo, ids[1]))(t); !e.Favorite {
		t.Errorf("engagement = %+v", e)
	}
}
