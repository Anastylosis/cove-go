//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// itItemKeepsItsPlace puts two videos in a group through the videos, which
// gives both the place 0, and titles the second.
func itItemKeepsItsPlace(t *testing.T, c *Client, vs []Video) {
	t.Helper()
	ctx := context.Background()
	g := must(c.CreateGroup(ctx, GroupCreate{Name: "cove-go-it-" + randHex(3)}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), g.ID) })
	for _, v := range vs {
		var in []VideoGroupMember
		for _, r := range must(c.GetVideo(ctx, v.ID))(t).Groups {
			in = append(in, VideoGroupMember{GroupID: r.ID, Index: r.VideoIndex})
		}
		_ = must(c.UpdateVideo(ctx, v.ID, VideoUpdate{Groups: append(in, VideoGroupMember{GroupID: g.ID})}))(t)
	}
	before := must(c.GroupItems(ctx, g.ID))(t)
	_ = must(c.UpdateGroupItem(ctx, g.ID, before[1].ID, GroupItemUpdate{Title: ptr("second")}))(t)
	after := must(c.GroupItems(ctx, g.ID))(t)
	if len(after) != 2 || after[1].ID != before[1].ID || *after[1].Title != "second" {
		t.Errorf("items after titling the second = %+v, before %+v", after, before)
	}
}

func TestIntegrationGroups(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })

	g := must(c.CreateGroup(ctx, GroupCreate{Name: name, Aliases: "alias", Date: "2026-03-04", StudioID: studio.ID,
		Director: "D", Description: "about", URLs: []string{"https://g.test/1"}, TagIDs: []int{tag.ID}}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), g.ID) })
	sub := must(c.CreateGroup(ctx, GroupCreate{Name: name + " sub"}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), sub.ID) })
	if g.Kind != GroupStatic || *g.StudioID != studio.ID || len(g.Tags) != 1 || *g.Director != "D" {
		t.Errorf("created group = %+v", g)
	}
	if got := must(c.GetGroup(ctx, g.ID))(t); got.Name != name || len(got.URLs) != 1 {
		t.Errorf("read group = %+v", got)
	}
	if got := must(c.FindGroupByName(ctx, name))(t); got.ID != g.ID {
		t.Errorf("found group %d, want %d", got.ID, g.ID)
	}
	if gs, total, err := c.FindGroups(ctx, GroupFilter{TagIDs: []int{tag.ID}, Kind: GroupStatic}, ListOptions{PerPage: 10}); err != nil || total != 1 || gs[0].ID != g.ID {
		t.Errorf("groups by tag = %v, %d, %v", gs, total, err)
	}

	u := must(c.UpdateGroup(ctx, g.ID, GroupUpdate{Director: ptr("E"), URLs: []string{}, ShowInVideoLists: ptr(true)}))(t)
	if *u.Director != "E" || len(u.URLs) != 0 || !u.ShowInVideoLists || *u.Description != "about" {
		t.Errorf("updated group = %+v", u)
	}
	cl := must(c.ClearGroupFields(ctx, g.ID, GroupFieldAliases, GroupFieldDate, GroupFieldStudio, GroupFieldDirector, GroupFieldDescription))(t)
	if cl.Aliases != nil || cl.Date != nil || cl.StudioID != nil || cl.Director != nil || cl.Description != nil {
		t.Errorf("cleared group = %+v", cl)
	}
	_ = must(c.BulkUpdateGroups(ctx, []int{g.ID, sub.ID}, GroupBulkUpdate{Director: ptr("F"), TagIDs: []int{tag.ID}, TagMode: BulkAdd}))(t)
	if got := must(c.GetGroup(ctx, sub.ID))(t); got.Director == nil || *got.Director != "F" || len(got.Tags) != 1 {
		t.Errorf("bulk-updated sub = %+v", got)
	}
	noErr(t, c.ReorderGroups(ctx, []int{sub.ID, g.ID}, 0))
	if a, b := must(c.GetGroup(ctx, sub.ID))(t), must(c.GetGroup(ctx, g.ID))(t); a.SortOrder != 0 || b.SortOrder != 1 {
		t.Errorf("sort orders %d, %d", a.SortOrder, b.SortOrder)
	}

	vs, _, err := c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 2})
	if err != nil || len(vs) < 2 {
		t.Fatalf("two rig videos: %v, %v", vs, err)
	}
	itItemKeepsItsPlace(t, c, vs) // changes the videos' groups, so before they have items here
	a := must(c.AddGroupItem(ctx, g.ID, GroupItemCreate{Kind: GroupItemVideo, HostID: vs[0].ID, Notes: "n"}))(t)
	r := must(c.AddGroupItem(ctx, g.ID, GroupItemCreate{Kind: GroupItemVideoRange, HostID: vs[1].ID, StartSec: ptr(0.0), EndSec: ptr(1.0), Title: "range"}))(t)
	if r.OrderIndex != 1 || *r.Title != "range" || r.HostType != KindVideo {
		t.Errorf("range item = %+v", r)
	}
	noErr(t, c.AddSubGroup(ctx, g.ID, sub.ID, SubGroupOptions{Description: "inner"}))
	var he *HTTPError
	if err := c.AddSubGroup(ctx, sub.ID, g.ID, SubGroupOptions{}); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("a cycle = %v", err)
	}
	if err := c.AddSubGroup(ctx, g.ID, sub.ID, SubGroupOptions{}); !errors.Is(err, ErrConflict) {
		t.Errorf("a sub-group twice = %v", err)
	}
	if subs := must(c.SubGroups(ctx, g.ID))(t); len(subs) != 1 || *subs[0].OrderIndexInParent != 2 {
		t.Errorf("sub-groups = %+v", subs)
	}
	if cg := must(c.ContainingGroups(ctx, sub.ID))(t); len(cg) != 1 || cg[0].ID != g.ID {
		t.Errorf("containing groups = %+v", cg)
	}

	up := must(c.UpdateGroupItem(ctx, g.ID, r.ID, GroupItemUpdate{EndSec: ptr(2.0)}))(t)
	if *up.EndSec != 2 || *up.Title != "range" {
		t.Errorf("updated item = %+v", up)
	}
	if got := must(c.ClearGroupItemFields(ctx, g.ID, a.ID, GroupItemFieldNotes))(t); got.Notes != nil {
		t.Errorf("cleared item notes = %v", *got.Notes)
	}
	noErr(t, c.ReorderGroupContents(ctx, g.ID, GroupContent{ID: sub.ID, SubGroup: true}, GroupContent{ID: r.ID}, GroupContent{ID: a.ID}))
	items := must(c.GroupItems(ctx, g.ID))(t)
	ids := []int{}
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	if !slices.Equal(ids, []int{r.ID, a.ID}) {
		t.Errorf("items after reorder = %v, want %v", ids, []int{r.ID, a.ID})
	}
	noErr(t, c.ReorderGroupItems(ctx, g.ID, []int{a.ID, r.ID}, 0))
	if its, total, err := c.FindGroupItems(ctx, g.ID, ListOptions{PerPage: 1, Sort: "title"}); err != nil || total != 2 || len(its) != 1 {
		t.Errorf("item page = %v, %d, %v", its, total, err)
	}
	if pm := must(c.GroupPlaybackManifest(ctx, g.ID))(t); len(pm) < 2 || pm[0].Src == "" {
		t.Errorf("manifest = %+v", pm)
	}
	spans := must(c.AddGroupSpans(ctx, g.ID, GroupSpan{VideoID: vs[0].ID, StartSec: ptr(0.0), EndSec: ptr(0.5), Title: "span"}))(t)
	if len(spans) != 1 || spans[0].Kind != GroupItemVideoRange {
		t.Errorf("span items = %+v", spans)
	}
	noErr(t, c.DeleteGroupItem(ctx, g.ID, spans[0].ID))
	if n := must(c.RemoveGroupHosts(ctx, g.ID, GroupItemVideo, vs[0].ID))(t); n != 1 {
		t.Errorf("removed %d hosts, want 1", n)
	}
	noErr(t, c.ReorderSubGroups(ctx, g.ID, []int{sub.ID}))
	noErr(t, c.RemoveSubGroup(ctx, g.ID, sub.ID))
	if err := c.RemoveSubGroup(ctx, g.ID, sub.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing it again = %v", err)
	}

	srcs := must(c.DynamicGroupSources(ctx))(t)
	if len(srcs) == 0 {
		t.Fatal("no dynamic group sources")
	}
	dyn := must(c.CreateGroup(ctx, GroupCreate{Name: name + " dyn", Kind: GroupDynamic, QuerySourceKey: srcs[0].Key}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), dyn.ID) })
	if dyn.Kind != GroupDynamic {
		t.Errorf("created dynamic group = %+v", dyn)
	}
	if got := must(c.UpdateGroup(ctx, dyn.ID, GroupUpdate{Kind: ptr(GroupStatic)}))(t); got.Kind != GroupStatic {
		t.Errorf("made static, kind = %s", got.Kind)
	}
	if got := must(c.UpdateGroup(ctx, dyn.ID, GroupUpdate{Kind: ptr(GroupDynamic), QuerySourceKey: &srcs[0].Key}))(t); got.Kind != GroupDynamic {
		t.Errorf("made dynamic again, kind = %s", got.Kind)
	}
	noErr(t, c.SetGroupQuery(ctx, sub.ID, GroupQuery{SourceKey: srcs[0].Key}))
	if got := must(c.GetGroup(ctx, sub.ID))(t); got.Kind != GroupDynamic {
		t.Errorf("after a query kind = %s", got.Kind)
	}
	if _, err := c.AddGroupItem(ctx, sub.ID, GroupItemCreate{Kind: GroupItemVideo, HostID: vs[0].ID}); !errors.As(err, &he) || he.StatusCode != 400 {
		t.Errorf("an item in a dynamic group = %v", err)
	}
	noErr(t, c.SnapshotGroup(ctx, sub.ID))
	if got := must(c.GetGroup(ctx, sub.ID))(t); got.Kind != GroupStatic {
		t.Errorf("after a snapshot kind = %s", got.Kind)
	}

	job := must(c.DeleteGroups(ctx, []int{sub.ID}))(t)
	if _, err := c.WaitJob(ctx, job, pollEvery); err != nil {
		t.Fatal(err)
	}
	noErr(t, c.DeleteGroup(ctx, g.ID))
	for _, id := range []int{g.ID, sub.ID} {
		if _, err := c.GetGroup(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleted group %d = %v", id, err)
		}
	}
}
