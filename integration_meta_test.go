//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestIntegrationListAll(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	var made []int
	for _, p := range []PerformerCreate{{Name: name}, {Name: name, Disambiguation: "other"}} {
		created := must(c.CreatePerformer(ctx, p))(t)
		made = append(made, created.ID)
	}
	t.Cleanup(func() {
		for _, id := range made {
			_ = c.DeletePerformer(context.Background(), id)
		}
	})
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name, Aliases: []string{name + "-alias"}}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })

	ps := must(c.FindAllPerformers(ctx))(t)
	if !slices.IsSortedFunc(ps, func(a, b Performer) int { return a.ID - b.ID }) {
		t.Error("performers are not in id order")
	}
	found := 0
	for _, p := range ps {
		if slices.Contains(made, p.ID) {
			found++
		}
	}
	if found != 2 {
		t.Errorf("found %d of the 2 performers named %s", found, name)
	}
	ss := must(c.FindAllStudios(ctx))(t)
	i := slices.IndexFunc(ss, func(s Studio) bool { return s.ID == studio.ID })
	if i < 0 || !slices.Contains(ss[i].Aliases, name+"-alias") {
		t.Errorf("studio %d not listed with its alias", studio.ID)
	}
}

func TestIntegrationStrictDurationSearch(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	started := must(c.StartDuplicateSearch(ctx, DuplicateSearch{MatchType: MatchPhash}))(t)
	t.Cleanup(func() { _ = c.DeleteDuplicateSearch(context.Background(), started.SearchID) })
	wctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if _, err := c.WaitJob(wctx, started.JobID, pollEvery); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DuplicateGroups(ctx, started.SearchID); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationIdentifyRefusesAnUnknownSource(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	v := rigVideos(t, c, 1)[0]
	_, err := c.StartIdentify(ctx, IdentifyOptions{VideoIDs: []int{v.ID}, Sources: []string{"https://cove-go-it.invalid/graphql"}})
	if err == nil {
		t.Fatal("identify against a server Cove does not have was started")
	}
}

func TestIntegrationScrapeWithNoScraper(t *testing.T) {
	_, err := client(t).ScrapeVideoURL(context.Background(), "http://cove-go-it.invalid/scene/1")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestIntegrationReadText(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	host, box := s.dir("t")
	s.clip(host, "clip.mp4")
	want := "1\n00:00:01,000 --> 00:00:02,000\ncove-go " + randHex(4) + "\n"
	srt := filepath.Join(host, "clip.en.srt")
	if err := os.WriteFile(srt, []byte(want), 0o666); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	_ = os.Chtimes(srt, old, old)
	s.scan(ctx, box)
	tx := must(s.c.FindTextByPath(ctx, box+"/clip.en.srt"))(t)
	got := must(s.c.ReadText(ctx, tx.ID))(t)
	if string(got) != want {
		t.Errorf("read %q, want %q", got, want)
	}
	if _, err := s.c.ReadText(ctx, 1<<30); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing text: %v", err)
	}
}

func TestIntegrationMergePinsEmptyLists(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	host, box := s.dir("pin")
	s.clip(host, "keep.mp4")
	s.clip(host, "lose.mp4")
	s.scan(ctx, box)
	keep, lose := s.video(ctx, box+"/keep.mp4"), s.video(ctx, box+"/lose.mp4")
	tag := must(s.c.CreateTag(ctx, TagCreate{Name: "cove-go-it-" + randHex(3)}))(t)
	t.Cleanup(func() { _ = s.c.DeleteTag(context.Background(), tag.ID) })
	noErr(t, s.c.AddVideoTags(ctx, lose.ID, tag.ID))
	noErr(t, s.c.AddVideoURLs(ctx, lose.ID, "https://cove-go-it.invalid/lose"))
	merged := must(s.c.MergeVideos(ctx, keep.ID, []int{lose.ID}, MergeOptions{Metadata: &MergeMetadata{
		TagIDs: []int{}, PerformerIDs: []int{}, URLs: []string{}, RemoteIDs: []RemoteID{},
	}}))(t)
	if len(merged.Tags) != 0 || len(merged.URLs) != 0 {
		t.Errorf("empty lists did not pin: tags %+v urls %v", merged.Tags, merged.URLs)
	}
}

func TestIntegrationBrowseShowsTheDisk(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	host, box := s.dir("browse")
	p := s.clip(host, "clip.mp4")
	s.scan(ctx, box)
	es := must(s.c.Browse(ctx, box))(t)
	if len(es) != 1 || es[0].Path != box+"/clip.mp4" {
		t.Fatalf("browse = %+v", es)
	}
	// Gone from disk behind Cove's back: the library still lists it, the
	// disk does not.
	noErr(t, os.Remove(p))
	if es := must(s.c.Browse(ctx, box))(t); len(es) != 0 {
		t.Errorf("browse after the file went = %+v", es)
	}
	if v, err := s.c.FindVideoByPath(ctx, box+"/clip.mp4"); err != nil || v == nil {
		t.Errorf("Cove forgot the file at once (%v); the docs say it keeps it until a clean", err)
	}
}
