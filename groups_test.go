package cove

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const groupJSON = `{"id":7,"name":"G","kind":"static","frontImagePath":"/api/groups/7/image?access_token=secret","orderIndexInParent":1,"items":[{"id":7,"name":"G"}],"totalCount":1,"jobId":"j-1","removed":2}`

func TestGroupRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, groupJSON)
	g := must(c.GetGroup(ctx, 7))(t)
	if g.ID != 7 || *g.FrontImagePath != "/api/groups/7/image" {
		t.Errorf("GetGroup = %+v", g)
	}
	_ = must(c.CreateGroup(ctx, GroupCreate{Name: "G", Date: "2026-03", TagIDs: []int{1}, Kind: GroupStatic,
		AllowedHostTypes: []Kind{KindVideo}}))(t)
	_ = must(c.UpdateGroup(ctx, 7, GroupUpdate{Name: ptr("H"), Rating: ptr(80), URLs: []string{}, Kind: ptr(GroupStatic)}))(t)
	_ = must(c.ClearGroupFields(ctx, 7, GroupFieldAliases, GroupFieldStudio))(t)
	noErr(t, c.DeleteGroup(ctx, 7))
	if j := must(c.DeleteGroups(ctx, []int{7, 8}))(t); j != "j-1" {
		t.Errorf("DeleteGroups = %q", j)
	}
	_ = must(c.BulkUpdateGroups(ctx, []int{7, 8}, GroupBulkUpdate{Director: ptr("D"), TagIDs: []int{3}, TagMode: BulkAdd, Clear: []GroupField{GroupFieldDate}}))(t)
	gs, total, err := c.FindGroups(ctx, GroupFilter{NameIncludes: "G", Kind: GroupStatic, StudioIDs: []int{2}, TagIDs: []int{3},
		Criteria: map[string]any{"favoriteCriterion": map[string]any{"value": true}}}, ListOptions{Page: 2, PerPage: 10})
	if err != nil || total != 1 || len(gs) != 1 {
		t.Errorf("FindGroups = %v, %d, %v", gs, total, err)
	}
	noErr(t, c.ReorderGroups(ctx, []int{8, 7}, 3))
	noErr(t, c.SnapshotGroup(ctx, 7))
	noErr(t, c.AddSubGroup(ctx, 7, 8, SubGroupOptions{Position: ptr(0), Description: "first"}))
	noErr(t, c.AddSubGroup(ctx, 7, 9, SubGroupOptions{}))
	noErr(t, c.RemoveSubGroup(ctx, 7, 8))
	noErr(t, c.ReorderSubGroups(ctx, 7, []int{9, 8}))

	for i, w := range []struct{ method, path, body string }{
		{"GET", "/api/groups/7", ""},
		{"POST", "/api/groups", `{"name":"G","date":"2026-03","tagIds":[1],"kind":"static","allowedHostTypes":["video"]}`},
		{"PUT", "/api/groups/7", `{"name":"H","rating":80,"kind":"static","urls":[]}`},
		{"PUT", "/api/groups/7", `{"clearFields":["aliases","studioId"]}`},
		{"DELETE", "/api/groups/7", ""},
		{"DELETE", "/api/groups/bulk", `{"ids":[7,8]}`},
		{"POST", "/api/groups/bulk", `{"clearFields":["date"],"director":"D","ids":[7,8],"tagIds":[3],"tagMode":"add"}`},
		{"POST", "/api/groups/find", `{"findFilter":{"page":2,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":{"favoriteCriterion":{"value":true},"kindCriterion":{"value":"static","modifier":"equals"},"nameCriterion":{"value":"G","modifier":"includes"},"studiosCriterion":{"value":[2],"modifier":"includes"},"tagsCriterion":{"value":[3],"modifier":"includes"}}}`},
		{"PUT", "/api/groups/reorder", `{"ids":[8,7],"startIndex":3}`},
		{"POST", "/api/groups/7/snapshot", ""},
		{"POST", "/api/groups/7/subgroups", `{"description":"first","orderIndex":0,"subGroupId":8}`},
		{"POST", "/api/groups/7/subgroups", `{"subGroupId":9}`},
		{"DELETE", "/api/groups/7/subgroups/8", ""},
		{"PUT", "/api/groups/7/subgroups/reorder", `{"subGroupIds":[9,8]}`},
	} {
		wantReq(t, *got, i, w.method, w.path, w.body)
	}

	n := len(*got)
	for _, err := range []error{
		func() error { _, err := c.CreateGroup(ctx, GroupCreate{Name: " "}); return err }(),
		func() error { _, err := c.UpdateGroup(ctx, 7, GroupUpdate{Director: ptr("")}); return err }(),
		func() error { _, err := c.ClearGroupFields(ctx, 7, "name"); return err }(),
		second(c.BulkUpdateGroups(ctx, []int{7}, GroupBulkUpdate{Clear: []GroupField{GroupFieldAliases}})),
		second(c.BulkUpdateGroups(ctx, nil, GroupBulkUpdate{})),
		second(c.BulkUpdateGroups(ctx, []int{7}, GroupBulkUpdate{Date: ptr(" ")})),
		second(c.FindAllGroups(ctx, GroupFilter{Kind: "Static"})),
		func() error { _, err := c.DeleteGroups(ctx, nil); return err }(),
		func() error { _, err := c.FindGroupByName(ctx, ""); return err }(),
		c.ReorderGroups(ctx, nil, 0),
		c.SetGroupQuery(ctx, 7, GroupQuery{}),
		c.ReorderSubGroups(ctx, 7, nil),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestGroupListsAndLookup(t *testing.T) {
	ctx := context.Background()
	l, gotL := replier(t, 200, `[{"id":8,"name":"Sub","orderIndexInParent":2,"backImagePath":"/b?access_token=s"}]`)
	subs := must(l.SubGroups(ctx, 7))(t)
	if len(subs) != 1 || *subs[0].OrderIndexInParent != 2 || *subs[0].BackImagePath != "/b" {
		t.Errorf("SubGroups = %+v", subs)
	}
	_ = must(l.ContainingGroups(ctx, 8))(t)
	wantReq(t, *gotL, 0, "GET", "/api/groups/7/subgroups", "")
	wantReq(t, *gotL, 1, "GET", "/api/groups/8/containinggroups", "")

	f, _ := replier(t, 200, `{"items":[{"id":1,"name":"Groups Two"},{"id":2,"name":"group"}],"totalCount":2}`)
	if g := must(f.FindGroupByName(ctx, "GROUP"))(t); g.ID != 2 {
		t.Errorf("FindGroupByName = %+v", g)
	}
	if _, err := f.FindGroupByName(ctx, "other"); !errors.Is(err, ErrNotFound) {
		t.Errorf("FindGroupByName(other) = %v", err)
	}
}

func TestGroupItemRequests(t *testing.T) {
	ctx := context.Background()
	const items = `[{"id":3,"groupId":7,"orderIndex":1,"kind":"videoRange","hostType":"video","hostId":4,"videoId":4,"startSec":1.5,"endSec":3,"title":"T","notes":"N"}]`
	var got []recorded
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, recorded{r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type"), b})
		if r.Method == http.MethodPut {
			_, _ = w.Write([]byte(`{"id":3}`))
			return
		}
		_, _ = w.Write([]byte(items))
	})
	its := must(c.GroupItems(ctx, 7))(t)
	if len(its) != 1 || its[0].Kind != GroupItemVideoRange || *its[0].EndSec != 3 {
		t.Errorf("GroupItems = %+v", its)
	}
	_ = must(c.UpdateGroupItem(ctx, 7, 3, GroupItemUpdate{EndSec: ptr(4.0), Title: ptr("U")}))(t)
	_ = must(c.ClearGroupItemFields(ctx, 7, 3, GroupItemFieldNotes))(t)
	wantReq(t, got, 0, "GET", "/api/groups/7/items", "")
	wantReq(t, got, 1, "GET", "/api/groups/7/items", "")
	wantReq(t, got, 3, "PUT", "/api/groups/7/items/3", `{"orderIndex":0,"kind":"videoRange","startSec":1.5,"endSec":4,"title":"U","notes":"N"}`)
	wantReq(t, got, 6, "PUT", "/api/groups/7/items/3", `{"orderIndex":0,"kind":"videoRange","startSec":1.5,"endSec":3,"title":"T","notes":null}`)
	if _, err := c.UpdateGroupItem(ctx, 7, 99, GroupItemUpdate{Title: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("update of a missing item = %v", err)
	}

	w, gotW := replier(t, 200, `{"id":3,"groupId":7,"kind":"video","items":[{"id":3}],"totalCount":1,"removed":2}`)
	_ = must(w.AddGroupItem(ctx, 7, GroupItemCreate{Kind: GroupItemVideo, HostID: 4}))(t)
	_ = must(w.AddGroupItem(ctx, 7, GroupItemCreate{Kind: GroupItemVideoRange, HostID: 4, Position: ptr(0), StartSec: ptr(1.0), EndSec: ptr(2.0), Title: "R"}))(t)
	its, total, err := w.FindGroupItems(ctx, 7, ListOptions{Page: 2, PerPage: 5, Sort: "title", Desc: true, Query: "a b"})
	if err != nil || total != 1 || len(its) != 1 {
		t.Errorf("FindGroupItems = %v, %d, %v", its, total, err)
	}
	_, _, _ = w.FindGroupItems(ctx, 7, ListOptions{})
	noErr(t, w.DeleteGroupItem(ctx, 7, 3))
	if n := must(w.RemoveGroupHosts(ctx, 7, GroupItemImage, 5, 6))(t); n != 2 {
		t.Errorf("RemoveGroupHosts = %d", n)
	}
	noErr(t, w.ReorderGroupItems(ctx, 7, []int{3, 2}, 0))
	noErr(t, w.ReorderGroupContents(ctx, 7, GroupContent{ID: 3}, GroupContent{ID: 8, SubGroup: true}))
	for i, x := range []struct{ method, path, body string }{
		{"POST", "/api/groups/7/items", `{"hostId":4,"kind":"video","orderIndex":2147483647}`},
		{"POST", "/api/groups/7/items", `{"endSec":2,"hostId":4,"kind":"videoRange","orderIndex":0,"startSec":1,"title":"R"}`},
		{"GET", "/api/groups/7/items/page?direction=desc&page=2&perPage=5&q=a+b&sort=title", ""},
		{"GET", "/api/groups/7/items/page?page=1&perPage=1000", ""},
		{"DELETE", "/api/groups/7/items/3", ""},
		{"POST", "/api/groups/7/items/remove-hosts", `{"hostIds":[5,6],"kind":"image"}`},
		{"PUT", "/api/groups/7/items/reorder", `{"ids":[3,2],"startIndex":0}`},
		{"PUT", "/api/groups/7/contents/reorder", `{"entries":[{"kind":"item","id":3},{"kind":"group","id":8}]}`},
	} {
		wantReq(t, *gotW, i, x.method, x.path, x.body)
	}

	s, gotS := replier(t, 200, items)
	_ = must(s.AddGroupSpans(ctx, 7, GroupSpan{VideoID: 4, StartSec: ptr(0.0), EndSec: ptr(2.5), Title: "S"}, GroupSpan{VideoID: 4, SpanKey: "k", ProfileID: 2, DerivedQuery: &SpanQuery{Operator: SpanUnion, Operands: []SpanOperand{{Kind: "face"}}}}))(t)
	wantReq(t, *gotS, 0, "POST", "/api/groups/7/items/from-spans", `{"spans":[{"videoId":4,"startSec":0,"endSec":2.5,"title":"S"},{"spanKey":"k","videoId":4,"profileId":2,"derivedQuery":{"operator":"union","operands":[{"kind":"face"}]}}]}`)

	m, gotM := replier(t, 200, `{"items":[{"groupItemId":3,"hostType":"video","hostId":4,"videoId":4,"src":"/api/stream/video/4?access_token=s","startSec":0,"posterPath":"/p?access_token=s","hasVideoTrack":true}]}`)
	pm := must(m.GroupPlaybackManifest(ctx, 7))(t)
	if len(pm) != 1 || pm[0].Src != "/api/stream/video/4" || *pm[0].PosterPath != "/p" || !pm[0].HasVideoTrack {
		t.Errorf("GroupPlaybackManifest = %+v", pm)
	}
	wantReq(t, *gotM, 0, "GET", "/api/groups/7/playback-manifest", "")

	n := len(*gotW)
	for _, err := range []error{
		func() error { _, err := w.AddGroupItem(ctx, 7, GroupItemCreate{Kind: GroupItemVideo}); return err }(),
		func() error {
			_, err := w.AddGroupItem(ctx, 7, GroupItemCreate{Kind: GroupItemVideoRange, HostID: 4, StartSec: ptr(1.0)})
			return err
		}(),
		func() error { _, err := w.UpdateGroupItem(ctx, 7, 3, GroupItemUpdate{Title: ptr(" ")}); return err }(),
		func() error { _, err := w.ClearGroupItemFields(ctx, 7, 3, "kind"); return err }(),
		func() error { _, err := w.RemoveGroupHosts(ctx, 7, GroupItemImage); return err }(),
		w.ReorderGroupItems(ctx, 7, nil, 0),
		w.ReorderGroupContents(ctx, 7),
		func() error { _, err := w.AddGroupSpans(ctx, 7); return err }(),
		second(w.AddGroupSpans(ctx, 7, GroupSpan{SpanKey: "k", ProfileID: 1})),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*gotW) != n {
		t.Error("refused calls sent requests")
	}
}

// The stored places of items can repeat; Cove reads the one sent as a rank, so
// an update that does not move an item has to send where it is.
func TestGroupItemUpdateKeepsItsPlace(t *testing.T) {
	ctx := context.Background()
	var put string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			put = string(b)
			_, _ = w.Write([]byte(`{"id":3}`))
		case strings.HasSuffix(r.URL.Path, "/subgroups"):
			_, _ = w.Write([]byte(`[{"id":8,"orderIndexInParent":0},{"id":9,"orderIndexInParent":2}]`))
		default:
			_, _ = w.Write([]byte(`[{"id":1,"orderIndex":0,"kind":"video"},{"id":2,"orderIndex":0,"kind":"video"},{"id":3,"orderIndex":2,"kind":"video"},{"id":4,"orderIndex":7,"kind":"video"}]`))
		}
	})
	for id, want := range map[int]string{2: `"orderIndex":1,`, 3: `"orderIndex":3,`, 4: `"orderIndex":5,`} {
		_ = must(c.UpdateGroupItem(ctx, 7, id, GroupItemUpdate{Title: ptr("T")}))(t)
		if !strings.Contains(put, want) {
			t.Errorf("item %d: sent %s, want %s", id, put, want)
		}
	}
	_ = must(c.UpdateGroupItem(ctx, 7, 4, GroupItemUpdate{Position: ptr(0)}))(t)
	if !strings.Contains(put, `"orderIndex":0,`) {
		t.Errorf("moved to 0: sent %s", put)
	}
	_ = must(c.UpdateGroupItem(ctx, 7, 3, GroupItemUpdate{Position: ptr(2)}))(t) // the number it is stored with
	if !strings.Contains(put, `"orderIndex":2,`) {
		t.Errorf("moved to 2: sent %s", put)
	}
}

func TestSetGroupQueryChecksTheSource(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `[{"key":"filter","displayName":"F"}]`)
	_ = must(c.DynamicGroupSources(ctx))(t)
	noErr(t, c.SetGroupQuery(ctx, 7, GroupQuery{SourceKey: "filter", JSON: `{"mode":"videos"}`, CacheTTL: ptr(60)}))
	if err := c.SetGroupQuery(ctx, 7, GroupQuery{SourceKey: "filtr"}); err == nil {
		t.Error("an unknown source accepted")
	}
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/groups/dynamic-sources", ""},
		{"GET", "/api/groups/dynamic-sources", ""},
		{"PUT", "/api/groups/7/query", `{"querySourceKey":"filter","queryJson":"{\"mode\":\"videos\"}","cacheTtlSec":60}`},
		{"GET", "/api/groups/dynamic-sources", ""},
	})
}

func TestDynamicGroupsCheckTheSource(t *testing.T) {
	ctx := context.Background()
	var sent []string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[{"key":"filter","displayName":"F"}]`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, r.Method+" "+r.URL.Path+" "+string(b))
		_, _ = w.Write([]byte(groupJSON))
	})
	_ = must(c.CreateGroup(ctx, GroupCreate{Name: "G", Kind: GroupDynamic, QuerySourceKey: "Filter"}))(t) // Cove ignores the case
	_ = must(c.UpdateGroup(ctx, 7, GroupUpdate{Kind: ptr(GroupDynamic), QuerySourceKey: ptr("filter"), QueryJSON: ptr("{}")}))(t)
	want := []string{
		`POST /api/groups {"name":"G","kind":"dynamic","querySourceKey":"Filter"}`,
		`PUT /api/groups/7 {"kind":"dynamic","querySourceKey":"filter","queryJson":"{}"}`,
	}
	if !slices.Equal(sent, want) {
		t.Errorf("sent %q, want %q", sent, want)
	}
	for i, err := range []error{
		second(c.CreateGroup(ctx, GroupCreate{Name: "G", Kind: GroupDynamic, QuerySourceKey: "filtr"})),
		second(c.CreateGroup(ctx, GroupCreate{Name: "G", Kind: GroupDynamic})),
		second(c.CreateGroup(ctx, GroupCreate{Name: "G", QuerySourceKey: "filter"})),
		second(c.CreateGroup(ctx, GroupCreate{Name: "G", Kind: GroupStatic, QueryJSON: "{}"})),
		second(c.UpdateGroup(ctx, 7, GroupUpdate{Kind: ptr(GroupDynamic), QuerySourceKey: ptr("filtr")})),
		second(c.UpdateGroup(ctx, 7, GroupUpdate{Kind: ptr(GroupDynamic)})),
		second(c.UpdateGroup(ctx, 7, GroupUpdate{QuerySourceKey: ptr("filter")})),
		second(c.UpdateGroup(ctx, 7, GroupUpdate{Kind: ptr(GroupStatic), QueryJSON: ptr("{}")})),
	} {
		if err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if len(sent) != len(want) {
		t.Errorf("a refused group was sent: %q", sent[len(want):])
	}
}
