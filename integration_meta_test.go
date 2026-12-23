//go:build integration || integration_rw

package cove

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

	ps := must(c.FindAllPerformers(ctx, PerformerFilter{}))(t)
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
	ss := must(c.FindAllStudios(ctx, StudioFilter{}))(t)
	i := slices.IndexFunc(ss, func(s Studio) bool { return s.ID == studio.ID })
	if i < 0 || !slices.Contains(ss[i].Aliases, name+"-alias") {
		t.Errorf("studio %d not listed with its alias", studio.ID)
	}
}

func TestIntegrationStrictDurationSearch(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	started := must(c.StartDuplicateSearch(ctx, DuplicateSearchOptions{MatchType: MatchPhash}))(t)
	t.Cleanup(func() { _ = c.DeleteDuplicateSearch(context.Background(), started.SearchID) })
	wctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if _, err := c.WaitJob(wctx, started.JobID, pollEvery); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DuplicateGroups(ctx, started.SearchID, ""); err != nil {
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

func TestIntegrationBulkMergeAlias(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	var tags []int
	for _, suffix := range []string{"a", "b", "c", "parent"} {
		tg := must(c.CreateTag(ctx, TagCreate{Name: name + " " + suffix}))(t)
		tags = append(tags, tg.ID)
	}
	t.Cleanup(func() {
		for _, id := range tags {
			_ = c.DeleteTag(context.Background(), id)
		}
	})
	yes := true
	_ = must(c.BulkUpdateTags(ctx, tags[:2], TagBulkUpdate{Organized: &yes, ParentIDs: []int{tags[3]}, ParentMode: BulkAdd}))(t)
	for _, id := range tags[:2] {
		if tg := must(c.GetTag(ctx, id))(t); !tg.Organized || len(tg.Parents) != 1 {
			t.Errorf("bulk-updated tag = %+v", tg)
		}
	}
	if tg := must(c.AddTagAlias(ctx, tags[0], name+"-alias"))(t); len(tg.Aliases) != 1 {
		t.Errorf("alias = %v", tg.Aliases)
	}
	merged := must(c.MergeTags(ctx, tags[0], []int{tags[1]}))(t)
	if merged.ID != tags[0] {
		t.Errorf("merged into %d", merged.ID)
	}
	if _, err := c.GetTag(ctx, tags[1]); !errors.Is(err, ErrNotFound) {
		t.Errorf("merged source = %v, want ErrNotFound", err)
	}
	job := must(c.DeleteTags(ctx, []int{tags[2], tags[3]}))(t)
	if _, err := c.WaitJob(ctx, job, pollEvery); err != nil {
		t.Fatal(err)
	}
	for _, id := range tags[2:] {
		if _, err := c.GetTag(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("bulk-deleted tag %d = %v", id, err)
		}
	}

	p1 := must(c.CreatePerformer(ctx, PerformerCreate{Name: name + " p1", Country: "XX"}))(t)
	p2 := must(c.CreatePerformer(ctx, PerformerCreate{Name: name + " p2"}))(t)
	t.Cleanup(func() {
		_ = c.DeletePerformer(context.Background(), p1.ID)
		_ = c.DeletePerformer(context.Background(), p2.ID)
	})
	_ = must(c.BulkUpdatePerformers(ctx, []int{p1.ID, p2.ID}, PerformerBulkUpdate{Favorite: &yes, Clear: []PerformerField{PerformerFieldCountry}}))(t)
	for _, g := range []Gender{GenderMale, GenderFemale, GenderTransgenderMale, GenderTransgenderFemale, GenderIntersex, "nonbinary"} {
		if got := must(c.UpdatePerformer(ctx, p1.ID, PerformerUpdate{Gender: &g}))(t); got.Gender == nil || !strings.EqualFold(string(*got.Gender), string(g)) {
			t.Errorf("gender %s became %v", g, got.Gender)
		}
	}
	for _, ci := range []Circumcised{CircumcisedCut, CircumcisedUncut} {
		if got := must(c.UpdatePerformer(ctx, p1.ID, PerformerUpdate{Circumcised: &ci}))(t); got.Circumcised == nil || *got.Circumcised != ci {
			t.Errorf("circumcised %s became %v", ci, got.Circumcised)
		}
	}
	if got := must(c.GetPerformer(ctx, p1.ID))(t); !got.Favorite || got.Country != nil {
		t.Errorf("bulk-updated performer = %+v", got)
	}
	if got := must(c.MergePerformers(ctx, p1.ID, []int{p2.ID}))(t); got.ID != p1.ID {
		t.Errorf("merged performer = %+v", got)
	}

	s1 := must(c.CreateStudio(ctx, StudioCreate{Name: name + " s1", Details: "d"}))(t)
	s2 := must(c.CreateStudio(ctx, StudioCreate{Name: name + " s2"}))(t)
	t.Cleanup(func() {
		_ = c.DeleteStudio(context.Background(), s1.ID)
		_ = c.DeleteStudio(context.Background(), s2.ID)
	})
	_ = must(c.BulkUpdateStudios(ctx, []int{s1.ID}, StudioBulkUpdate{Organized: &yes, Clear: []StudioField{StudioFieldDetails}}))(t)
	if got := must(c.GetStudio(ctx, s1.ID))(t); !got.Organized || got.Details != nil {
		t.Errorf("bulk-updated studio = %+v", got)
	}
	if got := must(c.AddStudioAlias(ctx, s1.ID, name+"-s-alias"))(t); len(got.Aliases) != 1 {
		t.Errorf("studio alias = %v", got.Aliases)
	}
	if got := must(c.MergeStudios(ctx, s1.ID, []int{s2.ID}))(t); got.ID != s1.ID {
		t.Errorf("merged studio = %+v", got)
	}
}

func TestIntegrationEntityMetadataServerUnconfigured(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	if ms := must(c.MetadataServers(ctx))(t); len(ms) > 0 {
		t.Skip("the rig has a metadata server configured")
	}
	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	perf := must(c.CreatePerformer(ctx, PerformerCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), perf.ID) })
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })

	if got, err := c.SearchTagMetadataServer(ctx, tag.ID, MetadataSearch{}); err != nil || len(got) != 0 {
		t.Errorf("tag search = %v, %v", got, err)
	}
	if got, err := c.SearchPerformerMetadataServer(ctx, perf.ID, MetadataSearch{Term: "x"}); err != nil || len(got) != 0 {
		t.Errorf("performer search = %v, %v", got, err)
	}
	if got, err := c.SearchStudioMetadataServer(ctx, studio.ID, MetadataSearch{}); err != nil || len(got) != 0 {
		t.Errorf("studio search = %v, %v", got, err)
	}
	var he *HTTPError
	const ep = "https://box.invalid/graphql"
	if _, err := c.FetchMetadataServerTags(ctx, ep, []string{"x"}); !errors.As(err, &he) {
		t.Errorf("unconfigured tag fetch = %v", err)
	}
	if _, err := c.ImportTagFromMetadataServer(ctx, tag.ID, TagImport{Endpoint: ep, RemoteID: "x"}); !errors.As(err, &he) {
		t.Errorf("unconfigured tag import = %v", err)
	}
	if _, err := c.StartTagMetadataServerBatch(ctx, MetadataServerBatch{Endpoint: ep, IDs: []int{tag.ID}}); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("unconfigured batch = %v", err)
	}
}

func TestIntegrationResearchUnconfigured(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	if ms := must(c.MetadataServers(ctx))(t); len(ms) > 0 {
		t.Skip("the rig has a metadata server configured")
	}
	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	perf := must(c.CreatePerformer(ctx, PerformerCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), perf.ID) })
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })
	vs, _, err := c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 1})
	if err != nil || len(vs) == 0 {
		t.Fatalf("a rig video: %v, %v", vs, err)
	}
	video := vs[0]

	if p, err := c.ResearchTag(ctx, tag.ID, ResearchQuery{}); err != nil || len(p.Candidates) != 0 || p.Threshold <= 0 {
		t.Errorf("tag research = %+v, %v", p, err)
	}
	if p, err := c.ResearchPerformer(ctx, perf.ID, ResearchQuery{Term: "x"}); err != nil || len(p.Candidates) != 0 {
		t.Errorf("performer research = %+v, %v", p, err)
	}
	if p, err := c.ResearchStudio(ctx, studio.ID, ResearchQuery{}); err != nil || len(p.Candidates) != 0 {
		t.Errorf("studio research = %+v, %v", p, err)
	}
	if p, err := c.ResearchVideo(ctx, video.ID, ResearchQuery{}); err != nil || len(p.Candidates) != 0 {
		t.Errorf("video research = %+v, %v", p, err)
	}
	var he *HTTPError
	if _, err := c.ResearchTag(ctx, tag.ID, ResearchQuery{Endpoints: []string{"https://box.invalid/graphql"}}); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("research on an unknown server = %v", err)
	}
	if _, err := c.ResearchTag(ctx, 1<<30, ResearchQuery{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("research of a missing tag = %v", err)
	}

	const ep, rid = "https://box.invalid/graphql", "remote-1"
	for _, e := range []struct {
		kind Kind
		id   int
	}{{KindVideo, video.ID}, {KindTag, tag.ID}, {KindPerformer, perf.ID}, {KindStudio, studio.ID}} {
		if r, err := c.GetMatchResult(ctx, e.kind, e.id); err != nil || r != nil {
			t.Errorf("%s match result = %+v, %v", e.kind, r, err)
		}
		noErr(t, c.RejectMatch(ctx, e.kind, e.id, ep, rid))
		noErr(t, c.RejectMatch(ctx, e.kind, e.id, ep, rid)) // again: no error
		noErr(t, c.RestoreMatch(ctx, e.kind, e.id, ep, rid))
	}
	if _, err := c.GetMatchResult(ctx, KindTag, 1<<30); !errors.Is(err, ErrNotFound) {
		t.Errorf("match result of a missing tag = %v", err)
	}

	for _, start := range []func() (*ResearchRun, error){
		func() (*ResearchRun, error) { return c.StartTagResearch(ctx, MetadataServerBatch{IDs: []int{tag.ID}}) },
		func() (*ResearchRun, error) {
			return c.StartPerformerResearch(ctx, MetadataServerBatch{IDs: []int{perf.ID}})
		},
		func() (*ResearchRun, error) {
			return c.StartStudioResearch(ctx, MetadataServerBatch{IDs: []int{studio.ID}})
		},
	} {
		if _, err := start(); !errors.As(err, &he) || he.StatusCode != 400 {
			t.Errorf("research with no server configured = %v", err)
		}
	}
}

func TestIntegrationTagAndPerformerExtras(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	parent := must(c.CreateTag(ctx, TagCreate{Name: name + " parent"}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), parent.ID) })
	child := must(c.CreateTag(ctx, TagCreate{Name: name + " child", ParentIDs: []int{parent.ID}}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), child.ID) })

	g := must(c.TagGraph(ctx, map[string]any{"nameCriterion": map[string]any{"value": name, "modifier": "includes"}}))(t)
	if len(g.Nodes) != 2 || len(g.Links) != 1 || g.Links[0].Source != parent.ID || g.Links[0].Target != child.ID {
		t.Errorf("TagGraph = %+v", g)
	}
	if segs, err := c.TagSegments(ctx, child.ID, 5); err != nil || len(segs) != 0 {
		t.Errorf("TagSegments = %v, %v", segs, err)
	}
	if _, err := c.SegmentTitles(ctx, "", true); err != nil {
		t.Error(err)
	}

	p := must(c.CreatePerformer(ctx, PerformerCreate{Name: name, Country: "XX"}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), p.ID) })
	cs := must(c.PerformerCountries(ctx))(t)
	if !slices.ContainsFunc(cs, func(x PerformerCountry) bool { return x.Value == "XX" && x.PerformerCount >= 1 }) {
		t.Errorf("countries = %+v", cs)
	}
	if ps, total, err := c.FindPerformersAppearingWith(ctx, p.ID, ListOptions{}); err != nil || total != 0 || len(ps) != 0 {
		t.Errorf("appears with = %v, %d, %v", ps, total, err)
	}
	if gs, total, err := c.FindPerformerGroups(ctx, p.ID, ListOptions{PerPage: 5}); err != nil || total != 0 || len(gs) != 0 {
		t.Errorf("groups = %v, %d, %v", gs, total, err)
	}
	if pr, err := c.PerformerPairings(ctx, p.ID); err != nil || pr.PerformerID != p.ID || pr.VideoCount != 0 {
		t.Errorf("pairings = %+v, %v", pr, err)
	}
	if _, err := c.PreviewPerformerScrape(ctx, p.ID, PerformerScrape{URL: "https://performer.invalid/x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("scrape with no scraper for the site = %v, want ErrNotFound", err)
	}
	details := "cove-go-it scraped"
	got := must(c.ApplyPerformerScrape(ctx, p.ID, ScrapedPerformer{Details: &details, URLs: []string{"https://performer.test/s"}}, ScrapeApply{}))(t)
	if got.Details == nil || *got.Details != details || len(got.URLs) != 1 {
		t.Errorf("applied scrape = %+v", got)
	}
	tagName := "cove-go-it-" + randHex(4)
	scraped := ScrapedPerformer{Name: ptr(p.Name + " x"), Details: ptr("other"), TagNames: []string{tagName}}
	got = must(c.ApplyPerformerScrape(ctx, p.ID, scraped, ScrapeApply{ReplaceFields: []string{}, SkipCreatingTags: true}))(t)
	if got.Name != p.Name || *got.Details != details || len(got.Tags) != 0 {
		t.Errorf("a scrape that replaces nothing = %+v", got)
	}
	got = must(c.ApplyPerformerScrape(ctx, p.ID, scraped, ScrapeApply{}))(t)
	for _, tg := range got.Tags {
		t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tg.ID) })
	}
	if got.Name != *scraped.Name || *got.Details != "other" || len(got.Tags) != 1 {
		t.Errorf("a whole scrape = %+v", got)
	}
}

func TestIntegrationEngagement(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	id := rigVideos(t, c, 1)[0].ID
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = c.ClearRating(ctx, KindVideo, id, "")
		_, _ = c.SetFavorite(ctx, KindVideo, id, false)
		_ = c.ResetLikes(ctx, KindVideo, id)
		_ = c.ResetActivity(ctx, KindVideo, id)
	})

	e := must(c.SetRating(ctx, KindVideo, id, "", 70))(t)
	if e.Rating == nil || *e.Rating != 70 {
		t.Errorf("rating = %v", e.Rating)
	}
	if r := must(c.Ratings(ctx, KindVideo, id))(t); r["overall"] != 70 {
		t.Errorf("ratings = %v", r)
	}
	if e := must(c.ClearRating(ctx, KindVideo, id, ""))(t); e.Rating != nil {
		t.Errorf("cleared rating = %v", *e.Rating)
	}
	if e := must(c.SetFavorite(ctx, KindVideo, id, true))(t); !e.Favorite {
		t.Error("favorite not set")
	}

	noErr(t, c.RecordPlay(ctx, id))
	noErr(t, c.RecordPlay(ctx, id))
	if e := must(c.Engagement(ctx, KindVideo, id))(t); e.PlayCount != 2 || e.LastPlayedAt == nil {
		t.Errorf("after plays = %+v", e)
	}
	// Taking back the latest play clears the last-played time, even though
	// an earlier play remains.
	noErr(t, c.RemovePlay(ctx, id))
	if e := must(c.Engagement(ctx, KindVideo, id))(t); e.PlayCount != 1 || e.LastPlayedAt != nil {
		t.Errorf("after removing a play = %+v", e)
	}
	if n := must(c.AddLike(ctx, KindVideo, id))(t); n != 1 {
		t.Errorf("likes = %d", n)
	}
	past := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Second)
	if n := must(c.AddLikeAt(ctx, KindVideo, id, past))(t); n != 2 {
		t.Errorf("likes after a dated one = %d", n)
	}
	h := must(c.History(ctx, KindVideo, id))(t)
	if len(h.Plays) != 1 || len(h.Likes) != 2 {
		t.Errorf("history = %d plays, %d likes", len(h.Plays), len(h.Likes))
	}
	noErr(t, c.RemoveLikeAt(ctx, KindVideo, id, past))
	noErr(t, c.RemoveLike(ctx, KindVideo, id))
	es := must(c.Engagements(ctx, KindVideo, id))(t)
	if len(es) != 1 || es[0].LikeCount != 0 {
		t.Errorf("engagements = %+v", es)
	}

	noErr(t, c.RecordInteraction(ctx, "video", id, "opendetail", nil))
	is := must(c.Interactions(ctx, "video", id, 5))(t)
	if len(is) == 0 || is[0].Kind == "" || is[0].At.IsZero() {
		t.Errorf("interactions = %+v", is)
	}
	noErr(t, c.ResetPlays(ctx, id))
	noErr(t, c.ResetActivity(ctx, KindVideo, id))
	if e := must(c.Engagement(ctx, KindVideo, id))(t); e.PlayCount != 0 {
		t.Errorf("after resets = %+v", e)
	}
	if _, err := c.ResetAllActivity(ctx); err != nil {
		t.Error(err)
	}
}

func TestIntegrationEntityImages(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	video := rigVideos(t, c, 1)[0].ID
	if b, ct, err := c.EntityImage(ctx, KindVideo, video, 0); err != nil || len(b) == 0 || !strings.HasPrefix(ct, "image/") {
		t.Errorf("video cover = %d bytes, %q, %v", len(b), ct, err)
	}

	p := must(c.CreatePerformer(ctx, PerformerCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), p.ID) })
	tg := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tg.ID) })
	st := must(c.CreateStudio(ctx, StudioCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), st.ID) })

	g := must(c.CreateGroup(ctx, GroupCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), g.ID) })
	noErr(t, c.SetBackImage(ctx, KindGroup, g.ID, bytes.NewReader(tinyJPEG(t)), "image/jpeg"))
	if b, ct, err := c.BackImage(ctx, KindGroup, g.ID, 0); err != nil || len(b) == 0 || !strings.HasPrefix(ct, "image/") {
		t.Errorf("group back image = %d bytes, %q, %v", len(b), ct, err)
	}
	if got := must(c.GetGroup(ctx, g.ID))(t); got.BackImagePath == nil || strings.Contains(*got.BackImagePath, "access_token") {
		t.Errorf("group back image path = %v", got.BackImagePath)
	}
	noErr(t, c.DeleteBackImage(ctx, KindGroup, g.ID))
	if _, _, err := c.BackImage(ctx, KindGroup, g.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("group back image after delete = %v, want ErrNotFound", err)
	}

	for _, e := range []struct {
		kind Kind
		id   int
	}{{KindPerformer, p.ID}, {KindTag, tg.ID}, {KindStudio, st.ID}, {KindGroup, g.ID}} {
		if _, _, err := c.EntityImage(ctx, e.kind, e.id, 0); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s with no image = %v, want ErrNotFound", e.kind, err)
		}
		noErr(t, c.SetEntityImage(ctx, e.kind, e.id, bytes.NewReader(tinyJPEG(t)), "image/jpeg"))
		if b, ct, err := c.EntityImage(ctx, e.kind, e.id, 0); err != nil || len(b) == 0 || !strings.HasPrefix(ct, "image/") {
			t.Errorf("%s image = %d bytes, %q, %v", e.kind, len(b), ct, err)
		}
		noErr(t, c.SetEntityImageFrom(ctx, e.kind, e.id, ImageSource{VideoID: video}))
		noErr(t, c.DeleteEntityImage(ctx, e.kind, e.id))
		if _, _, err := c.EntityImage(ctx, e.kind, e.id, 0); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s after delete = %v, want ErrNotFound", e.kind, err)
		}
	}
	if got := must(c.GetPerformer(ctx, p.ID))(t); got.ImagePath != nil && strings.Contains(*got.ImagePath, "access_token") {
		t.Errorf("image path keeps the token: %s", *got.ImagePath)
	}
}

func TestIntegrationTaxonomy(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	key := "cove_go_it_" + randHex(3)

	cf := must(c.CreateCustomField(ctx, CustomFieldCreate{Key: key, Label: name, Type: "text", EntityTypes: []Kind{KindPerformer}}))(t)
	t.Cleanup(func() { _ = c.DeleteCustomField(context.Background(), cf.ID) })
	if cf.Filterable {
		t.Error("created filterable")
	}
	p := must(c.CreatePerformer(ctx, PerformerCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), p.ID) })
	got := must(c.UpdatePerformer(ctx, p.ID, PerformerUpdate{CustomFields: map[string]any{key: "blue"}}))(t)
	if got.CustomFields[key] != "blue" {
		t.Errorf("custom fields = %v", got.CustomFields)
	}
	label := name + " relabelled"
	if u := must(c.UpdateCustomField(ctx, cf.ID, CustomFieldUpdate{Label: &label}))(t); u.Label != label {
		t.Errorf("updated field = %+v", u)
	}
	if fs := must(c.CustomFields(ctx, KindPerformer))(t); !slices.ContainsFunc(fs, func(f CustomField) bool { return f.ID == cf.ID }) {
		t.Errorf("performer fields = %+v", fs)
	}
	// Replace with the current set plus one; nothing is lost.
	all := must(c.CustomFields(ctx, ""))(t)
	var defs []CustomFieldDefinition
	for _, f := range all {
		defs = append(defs, f.Definition())
	}
	defs = append(defs, CustomFieldDefinition{CustomFieldCreate: CustomFieldCreate{Key: key + "_n", Label: name + " n", Type: "number", EntityTypes: []Kind{KindVideo}}})
	after := must(c.ReplaceCustomFields(ctx, defs))(t)
	if len(after) != len(all)+1 {
		t.Errorf("replaced set has %d fields, want %d", len(after), len(all)+1)
	}
	for _, f := range after {
		if f.ID == cf.ID && f.Filterable {
			t.Error("the field became filterable")
		}
		if f.Key == key+"_n" {
			noErr(t, c.DeleteCustomField(ctx, f.ID))
		}
	}

	g := must(c.CreateTagGroup(ctx, TagGroupCreate{Name: name, Description: "d", Color: "#336699"}))(t)
	t.Cleanup(func() { _ = c.DeleteTagGroup(context.Background(), g.ID) })
	tag := must(c.CreateTag(ctx, TagCreate{Name: name, TagGroupID: g.ID}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	if gg := must(c.GetTagGroup(ctx, g.ID))(t); gg.TagCount != 1 {
		t.Errorf("tag group = %+v", gg)
	}
	order := 3
	if gg := must(c.UpdateTagGroup(ctx, g.ID, TagGroupUpdate{SortOrder: &order}))(t); gg.SortOrder != 3 || gg.Color == nil {
		t.Errorf("updated group = %+v", gg)
	}
	if gg := must(c.ClearTagGroupFields(ctx, g.ID, TagGroupFieldDescription, TagGroupFieldColor))(t); gg.Description != nil || gg.Color != nil {
		t.Errorf("cleared group = %+v", gg)
	}
	if gs := must(c.TagGroups(ctx))(t); !slices.ContainsFunc(gs, func(x TagGroup) bool { return x.ID == g.ID }) {
		t.Errorf("groups = %+v", gs)
	}

	video := rigVideos(t, c, 1)[0].ID
	conf := 0.5
	app := must(c.CreateTagApplication(ctx, TagApplicationCreate{HostType: KindVideo, HostID: video, TagID: tag.ID, SourceKey: "user", Confidence: &conf}))(t)
	t.Cleanup(func() { _ = c.RemoveTagFromEntity(context.Background(), KindVideo, video, tag.ID) })
	apps := must(c.TagApplications(ctx, TagApplicationFilter{HostType: KindVideo, HostID: video}))(t)
	if !slices.ContainsFunc(apps, func(a TagApplication) bool { return a.ID == app.ID && a.Tag.ID == tag.ID }) {
		t.Errorf("applications = %+v", apps)
	}
	if v := must(c.GetVideo(ctx, video))(t); !slices.ContainsFunc(v.Tags, func(x Tag) bool { return x.ID == tag.ID }) {
		t.Errorf("the application did not tag the video: %+v", v.Tags)
	}
	noErr(t, c.RemoveTagFromEntity(ctx, KindVideo, video, tag.ID))
	if err := c.RemoveTagFromEntity(ctx, KindVideo, video, tag.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing again = %v, want ErrNotFound", err)
	}
	app = must(c.CreateTagApplication(ctx, TagApplicationCreate{HostType: KindVideo, HostID: video, TagID: tag.ID}))(t)
	noErr(t, c.DeleteTagApplication(ctx, app.ID))

	// A tag set by an update is a link, which this leaves.
	noErr(t, c.AddVideoTags(ctx, video, tag.ID))
	_ = c.RemoveTagFromEntity(ctx, KindVideo, video, tag.ID)
	if v := must(c.GetVideo(ctx, video))(t); !slices.ContainsFunc(v.Tags, func(x Tag) bool { return x.ID == tag.ID }) {
		t.Error("RemoveTagFromEntity took off a tag set by an update")
	}
	noErr(t, c.RemoveVideoTags(ctx, video, tag.ID))
}

func TestIntegrationDeletingAVideoDeletesItsClips(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	host, box := s.dir("clips")
	s.clip(host, "parent.mp4")
	parent := must(c.CreateVideoFromFile(ctx, box+"/parent.mp4"))(t)
	clip := must(c.CreateVideo(ctx, VideoCreate{Title: "cove-go-it clip", ParentVideoID: parent.ID, ClipStartSec: ptr(0.0), ClipEndSec: ptr(1.0)}))(t)
	noErr(t, c.DeleteVideo(ctx, parent.ID, VideoDeletion{}))
	if _, err := c.GetVideo(ctx, clip.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the clip after its parent went = %v", err)
	}
}

func TestIntegrationAwkwardNames(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := `cove-go-it A\B_100%\` + randHex(3) + `\`
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })
	perf := must(c.CreatePerformer(ctx, PerformerCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), perf.ID) })
	group := must(c.CreateGroup(ctx, GroupCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), group.ID) })
	if x := must(c.FindTagByName(ctx, " "+name))(t); x.ID != tag.ID {
		t.Errorf("tag %d, want %d", x.ID, tag.ID)
	}
	if x := must(c.FindStudioByName(ctx, name))(t); x.ID != studio.ID {
		t.Errorf("studio %d, want %d", x.ID, studio.ID)
	}
	if x := must(c.FindPerformerByName(ctx, name))(t); x.ID != perf.ID {
		t.Errorf("performer %d, want %d", x.ID, perf.ID)
	}
	if x := must(c.FindGroupByName(ctx, name))(t); x.ID != group.ID {
		t.Errorf("group %d, want %d", x.ID, group.ID)
	}
}

func TestIntegrationTokensAndSessions(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	tok := must(c.CreateAPIToken(ctx, APITokenCreate{Name: name, ExpiresAt: time.Now().Add(time.Hour)}))(t)
	t.Cleanup(func() { _ = c.RevokeAPIToken(context.Background(), tok.ID) })
	if tok.Secret == "" || tok.ExpiresAt == nil {
		t.Errorf("new token = %+v", tok)
	}
	if ts := must(c.APITokens(ctx))(t); !slices.ContainsFunc(ts, func(x APIToken) bool { return x.ID == tok.ID }) {
		t.Errorf("tokens lack %s", tok.ID)
	}
	other := NewClient(c.baseURL, WithAPIToken(tok.Secret))
	if me := must(other.Me(ctx))(t); me.User.Kind != "apiToken" {
		t.Errorf("me through the new token = %+v", me.User)
	}
	noErr(t, c.RevokeAPIToken(ctx, tok.ID))
	var he *HTTPError
	if _, err := other.Me(ctx); !errors.As(err, &he) || he.StatusCode != http.StatusUnauthorized {
		t.Errorf("a revoked token = %v", err)
	}

	signInTurn(5)
	if _, err := c.BootstrapOwner(ctx, "cove-go-it", "x"+randHex(8)); !errors.Is(err, ErrConflict) {
		t.Errorf("a second owner = %v, want ErrConflict", err)
	}
	user, pass := os.Getenv("COVE_USER"), os.Getenv("COVE_PASSWORD")
	if user == "" || pass == "" {
		t.Skip("COVE_USER and COVE_PASSWORD not set")
	}
	s := must(c.Login(ctx, user, pass))(t)
	if s.Token == "" || s.RefreshToken == "" || !s.AccessExpires.After(time.Now()) {
		t.Errorf("session = %+v", s)
	}
	s2 := must(c.RefreshSession(ctx, s.RefreshToken))(t)
	if s2.RefreshToken == s.RefreshToken {
		t.Error("the refresh token did not rotate")
	}
	if s2.Username != user {
		t.Errorf("renewed session of %q, want %q", s2.Username, user)
	}
	if _, err := NewClient(c.baseURL, WithAPIToken(s.Token)).Me(ctx); !errors.As(err, &he) || he.StatusCode != http.StatusUnauthorized {
		t.Errorf("the access token from before the renewal = %v, want a 401", err)
	}
	if _, err := c.RefreshSession(ctx, s.RefreshToken); !errors.Is(err, ErrConflict) {
		t.Errorf("reusing a refresh token = %v, want ErrConflict", err)
	}
	noErr(t, c.Logout(ctx, s2.RefreshToken))
}

func TestIntegrationConfigAndScrapers(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	before := must(c.Config(ctx))(t)
	saved := must(c.SaveConfig(ctx, before))(t)
	after := must(c.Config(ctx))(t)
	b1, _ := json.Marshal(before)
	b2, _ := json.Marshal(after)
	b3, _ := json.Marshal(saved)
	if string(b1) != string(b2) || string(b2) != string(b3) {
		t.Errorf("saving the configuration unchanged changed it:\n%s\n%s", b1, b2)
	}

	ss := must(c.Scrapers(ctx))(t)
	rs := must(c.ReloadScrapers(ctx))(t)
	if len(rs) != len(ss) {
		t.Errorf("reload loaded %d scrapers, list had %d", len(rs), len(ss))
	}
	if m := must(c.MatchScrapers(ctx, "https://site.invalid/v/1", "video"))(t); len(m) != 0 {
		t.Errorf("scrapers for an unknown site = %+v", m)
	}
	if _, err := c.ScrapeURL(ctx, "no-such-scraper", "video", "https://site.invalid/v/1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a scrape with no such scraper = %v, want ErrNotFound", err)
	}
	if check := must(c.ValidateMetadataServer(ctx, "https://box.invalid/graphql", "not-a-key"))(t); check.Valid || check.Status == "" {
		t.Errorf("an unreachable server = %+v", check)
	}
}
