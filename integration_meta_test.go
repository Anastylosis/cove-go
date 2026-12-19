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

func TestIntegrationEntityUpdates(t *testing.T) {
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	tagID := itTagUpdates(t, c, name)
	itPerformerUpdates(t, c, name, tagID)
	itStudioUpdates(t, c, name, tagID)
}

func itTagUpdates(t *testing.T, c *Client, name string) int {
	ctx := context.Background()
	parent := must(c.CreateTag(ctx, TagCreate{Name: name + " parent"}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), parent.ID) })
	tag := must(c.CreateTag(ctx, TagCreate{Name: name, Description: "d", SortName: "s", Color: "#336699",
		ParentIDs: []int{parent.ID}, Aliases: []string{name + "-a"}, Organized: true}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	full := must(c.GetTag(ctx, tag.ID))(t)
	if !full.Organized || full.Color == nil || len(full.Parents) != 1 || full.Parents[0].ID != parent.ID || full.CreatedAt.IsZero() {
		t.Errorf("created tag = %+v", full)
	}
	desc := "cove-go-it description"
	got := must(c.UpdateTag(ctx, tag.ID, TagUpdate{Description: &desc, ParentIDs: []int{}}))(t)
	if got.Description == nil || *got.Description != desc || len(got.Parents) != 0 || len(got.Aliases) != 1 {
		t.Errorf("updated tag = %+v", got)
	}
	got = must(c.ClearTagFields(ctx, tag.ID, TagFieldDescription, TagFieldSortName, TagFieldColor))(t)
	if got.Description != nil || got.SortName != nil || got.Color != nil {
		t.Errorf("cleared tag = %+v", got)
	}
	return tag.ID
}

func itPerformerUpdates(t *testing.T, c *Client, name string, tagID int) {
	ctx := context.Background()
	perf := must(c.CreatePerformer(ctx, PerformerCreate{Name: name, Gender: GenderFemale, Birthdate: "1990-04",
		HeightCm: 168, Country: "XX", Details: "d", TagIDs: []int{tagID}, URLs: []string{"https://performer.test/a"}}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), perf.ID) })
	if perf.Gender == nil || *perf.Gender != GenderFemale || perf.HeightCm == nil || *perf.HeightCm != 168 ||
		perf.Birthdate == nil || len(perf.Tags) != 1 {
		t.Errorf("created performer = %+v", perf)
	}
	w, fav := 55, true
	gp := must(c.UpdatePerformer(ctx, perf.ID, PerformerUpdate{Weight: &w, Favorite: &fav, URLs: []string{}}))(t)
	if gp.Weight == nil || *gp.Weight != 55 || !gp.Favorite || len(gp.URLs) != 0 || len(gp.Tags) != 1 {
		t.Errorf("updated performer = %+v", gp)
	}
	gp = must(c.ClearPerformerFields(ctx, perf.ID, PerformerFieldBirthdate, PerformerFieldHeightCm, PerformerFieldDetails, PerformerFieldGender))(t)
	if gp.Birthdate != nil || gp.HeightCm != nil || gp.Details != nil || gp.Gender != nil || gp.Weight == nil {
		t.Errorf("cleared performer = %+v", gp)
	}
}

func itStudioUpdates(t *testing.T, c *Client, name string, tagID int) {
	ctx := context.Background()
	fav := true
	ps := must(c.CreateStudio(ctx, StudioCreate{Name: name + " parent"}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), ps.ID) })
	st := must(c.CreateStudio(ctx, StudioCreate{Name: name, ParentID: ps.ID, Details: "d", TagIDs: []int{tagID}}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), st.ID) })
	if st.ParentID == nil || *st.ParentID != ps.ID || len(st.Tags) != 1 {
		t.Errorf("created studio = %+v", st)
	}
	gs := must(c.UpdateStudio(ctx, st.ID, StudioUpdate{Organized: &fav, Aliases: []string{name + "-s"}}))(t)
	if !gs.Organized || len(gs.Aliases) != 1 {
		t.Errorf("updated studio = %+v", gs)
	}
	gs = must(c.ClearStudioFields(ctx, st.ID, StudioFieldParent, StudioFieldDetails))(t)
	if gs.ParentID != nil || gs.Details != nil || !gs.Organized {
		t.Errorf("cleared studio = %+v", gs)
	}
	other := must(c.CreateStudio(ctx, StudioCreate{Name: name + " other"}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), other.ID) })
	if _, err := c.UpdateStudio(ctx, other.ID, StudioUpdate{Name: &st.Name}); !errors.Is(err, ErrConflict) {
		t.Errorf("rename onto a taken name = %v, want ErrConflict", err)
	}
}
