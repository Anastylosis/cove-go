package cove

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const faceJSON = `{"id":5,"label":"L","performerId":9,"ignored":true,"primarySourceKey":"s","coverImageUrl":"/api/faces/5/image?v=1&access_token=secret","topSuggestion":{"performerId":-3,"confidence":0.5,"coverImageUrl":"/x?access_token=secret"}}`

func TestFaceRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, faceJSON)
	f := must(c.GetFace(ctx, 5))(t)
	if *f.CoverImageURL != "/api/faces/5/image?v=1" || *f.TopSuggestion.CoverImageURL != "/x" || f.TopSuggestion.PerformerID != -3 {
		t.Errorf("GetFace = %+v", f)
	}
	_ = must(c.UpdateFace(ctx, 5, f.Definition()))(t)
	_ = must(c.CreateFace(ctx, FaceDefinition{Label: "L"}))(t)
	_ = must(c.IgnoreFace(ctx, 5, false))(t)
	_ = must(c.LinkFace(ctx, 5, 9, true))(t)
	_ = must(c.UnlinkFace(ctx, 5))(t)
	_ = must(c.CreatePerformerFromFace(ctx, 5, "Ann", false))(t)
	_ = must(c.MergeFace(ctx, 6, 5))(t)
	_ = must(c.UndoFaceMerge(ctx, 5))(t)
	_ = must(c.DecideFaceSuggestion(ctx, 5, FaceDecision{PerformerID: -3, Verdict: FaceMerge, SecondaryPerformerIDs: []int{4}}))(t)
	_ = must(c.FaceDeleteImpact(ctx, 5))(t)
	noErr(t, c.DeleteFace(ctx, 5))
	noErr(t, c.SetEntityImage(ctx, KindFace, 5, strings.NewReader("x"), "image/png"))
	noErr(t, c.DeleteEntityImage(ctx, KindFace, 5))
	_, _, err := c.EntityImage(ctx, KindFace, 5, 64)
	noErr(t, err)
	wantReqs(t, append((*got)[:13:13], (*got)[14:]...), []reqCase{
		{"GET", "/api/faces/5", ""},
		{"PUT", "/api/faces/5", `{"label":"L","performerId":9,"ignored":true,"primarySourceKey":"s"}`},
		{"POST", "/api/faces", `{"label":"L","ignored":false}`},
		{"POST", "/api/faces/5/ignore", `{"ignored":false}`},
		{"POST", "/api/faces/5/link", `{"performerId":9,"setPerformerImage":true}`},
		{"POST", "/api/faces/5/link", `{"performerId":null}`},
		{"POST", "/api/faces/5/create-performer", `{"name":"Ann","setPerformerImage":false}`},
		{"POST", "/api/faces/5/merge-into", `{"targetFaceId":6}`},
		{"GET", "/api/faces/6", ""},
		{"POST", "/api/faces/5/undo-merge", ""},
		{"POST", "/api/faces/5/suggestions/decision", `{"performerId":-3,"decision":"merge","secondaryPerformerIds":[4]}`},
		{"GET", "/api/faces/5/delete-impact", ""},
		{"DELETE", "/api/faces/5", ""},
		{"DELETE", "/api/faces/5/image", ""},
		{"GET", "/api/faces/5/image?max=64", ""},
	})
	n := len(*got)
	for name, err := range map[string]error{
		"link to nobody":       second(c.LinkFace(ctx, 5, 0, false)),
		"a performer unnamed":  second(c.CreatePerformerFromFace(ctx, 5, " ", false)),
		"delete no faces":      second(c.DeleteFaces(ctx, nil)),
		"link no faces":        second(c.LinkFaces(ctx, FaceLinks{PerformerID: 9})),
		"top links of none":    second(c.LinkTopSuggestions(ctx, FaceTopLinks{})),
		"merge without link":   second(c.LinkTopSuggestions(ctx, FaceTopLinks{FaceIDs: []int{1}, MergeConflicting: true})),
		"faces in a performer": second(c.FacesIn(ctx, KindPerformer, 1)),
		"tracks nowhere":       second(c.FaceTracks(ctx, 5, KindVideo, 0)),
		"split nothing":        second(c.SplitFace(ctx, 5, KindVideo, 1, nil)),
		"split a tag":          second(c.SplitFace(ctx, 5, KindTag, 1, []string{"g"})),
		"not in a tag":         second(c.FaceNotPresent(ctx, 5, KindTag, 1)),
		"no moves":             second(c.MoveFaceAppearances(ctx, 5, nil, 0)),
		"a move of nil":        second(c.MoveFaceAppearances(ctx, 5, []FaceMove{{HostType: KindVideo, HostID: 1}}, 0)),
		"keys and everything":  second(c.MoveFaceAppearances(ctx, 5, []FaceMove{{HostType: KindVideo, HostID: 1, GroupKeys: []string{"g"}, Everything: true}}, 0)),
		"a move of nothing":    second(c.MoveFaceAppearances(ctx, 5, []FaceMove{{HostType: KindVideo, HostID: 1, GroupKeys: []string{}}}, 0)),
		"a move nowhere":       second(c.MoveFaceAppearances(ctx, 5, []FaceMove{{HostType: KindVideo}}, 0)),
	} {
		if err == nil {
			t.Errorf("%s was not refused", name)
		}
	}
	if len(*got) != n {
		t.Errorf("a refused call was sent: %+v", (*got)[n:])
	}
}

func TestFaceLists(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"items":[{"id":5,"distance":0.25,"appearanceId":3,"thumbnailUrl":"/t?access_token=secret","coverImageUrl":"/c?access_token=secret"}],"totalCount":1}`)
	fs := must(c.FindAllFaces(ctx, FaceFilter{LabelIncludes: "a", PathIncludes: "p", PerformerIDs: []int{9}, Linked: ptr(true),
		Ignored: ptr(false), HasSuggestion: ptr(false), Criteria: map[string]any{"performerId": 9}}))(t)
	if len(fs) != 1 || *fs[0].CoverImageURL != "/c" {
		t.Errorf("FindAllFaces = %+v", fs)
	}
	as, n, err := c.FaceAppearances(ctx, 5, ListOptions{Page: 2, PerPage: 10})
	noErr(t, err)
	if n != 1 || as[0].ThumbnailURL != "/t" {
		t.Errorf("FaceAppearances = %+v", as)
	}
	ss, _, err := c.SimilarFaces(ctx, 5, SimilarFaceFilter{Path: "/m", KindFamily: "k", Linked: ptr(true),
		OtherPerformer: ptr(false), Rejected: ptr(false), Candidates: 200}, ListOptions{Query: "q"})
	noErr(t, err)
	if ss[0].Distance != 0.25 || *ss[0].CoverImageURL != "/c" {
		t.Errorf("SimilarFaces = %+v", ss)
	}
	if _, n, err := c.FindFaces(ctx, FaceFilter{}, ListOptions{Page: 3, PerPage: 10}); n != 1 || err != nil {
		t.Errorf("FindFaces = %d, %v", n, err)
	}
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/faces/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"created_at","direction":"asc"},"objectFilter":{"hasSuggestionCriterion":{"value":false},"ignoredCriterion":{"value":false},"labelCriterion":{"value":"a","modifier":"includes"},"linkedCriterion":{"value":true},"pathCriterion":{"value":"p","modifier":"includes"},"performerId":9,"performersCriterion":{"value":[9],"modifier":"includes"}}}`},
		{"GET", "/api/faces/5/appearances?direction=asc&page=2&perPage=10&sort=title", ""},
		{"GET", "/api/faces/5/similar?k=200&kindFamily=k&linked=true&markedNotPerformer=false&otherPerformer=false&page=1&path=%2Fm&perPage=1000&q=q", ""},
		{"POST", "/api/faces/find", `{"findFilter":{"page":3,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":{}}`},
	})

	l, got := replier(t, 200, `[{"id":5,"performerId":-3,"coverImageUrl":"/c?access_token=secret","evidence":[{"faceId":2,"thumbnailUrl":"/t?access_token=secret"}],"groupKey":"g"}]`)
	if hs := must(l.FacesIn(ctx, KindVideo, 8))(t); *hs[0].CoverImageURL != "/c" {
		t.Errorf("FacesIn = %+v", hs)
	}
	_ = must(l.FacesIn(ctx, KindImage, 7))(t)
	if fs := must(l.PerformerFaces(ctx, 9))(t); *fs[0].CoverImageURL != "/c" {
		t.Errorf("PerformerFaces = %+v", fs)
	}
	_ = must(l.FaceDetections(ctx, 5))(t)
	_ = must(l.MergedFaces(ctx, 5))(t)
	if ss := must(l.FaceSuggestions(ctx, 5, 3))(t); ss[0].PerformerID != -3 || *ss[0].CoverImageURL != "/c" || *ss[0].Evidence[0].ThumbnailURL != "/t" {
		t.Errorf("FaceSuggestions = %+v", ss)
	}
	if ts := must(l.FaceTracks(ctx, 5, KindVideo, 8))(t); ts[0].GroupKey != "g" {
		t.Errorf("FaceTracks = %+v", ts)
	}
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/videos/8/faces", ""},
		{"GET", "/api/images/7/faces", ""},
		{"GET", "/api/performers/9/faces", ""},
		{"GET", "/api/faces/5/detections", ""},
		{"GET", "/api/faces/5/merged-faces", ""},
		{"GET", "/api/faces/5/suggestions?maxResults=3", ""},
		{"GET", "/api/faces/5/host-tracks?hostId=8&hostType=video", ""},
	})
}

func TestFaceBatches(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"jobId":"j","linked":[1],"rejected":[2],"succeeded":[3],"skipped":[{"faceId":4,"reason":"r"}],"failed":[{"faceId":5,"error":"e"}],"targetFaceId":6,"canSuggest":true,
		"outcomes":[{"hostType":"video","hostId":8,"targetFaceId":6},{"hostType":"image","hostId":7,"error":"no"}]}`)
	if id := must(c.DeleteFaces(ctx, []int{1, 2}))(t); id != "j" {
		t.Errorf("DeleteFaces = %q", id)
	}
	if r := must(c.LinkFaces(ctx, FaceLinks{PerformerID: 9, RejectIDs: []int{2}, Category: FaceReviewReady}))(t); r.Linked[0] != 1 || r.Failed[0].Error != "e" {
		t.Errorf("LinkFaces = %+v", r)
	}
	if r := must(c.LinkTopSuggestions(ctx, FaceTopLinks{FaceIDs: []int{3}, LinkConflicting: true, MergeConflicting: true}))(t); r.Succeeded[0] != 3 || r.Skipped[0].Reason != "r" {
		t.Errorf("LinkTopSuggestions = %+v", r)
	}
	if s := must(c.SplitFace(ctx, 5, KindVideo, 8, []string{"g"}))(t); s.TargetFaceID != 6 {
		t.Errorf("SplitFace = %+v", s)
	}
	if r := must(c.FaceNotPresent(ctx, 5, KindImage, 7))(t); *r.TargetFaceID != 6 {
		t.Errorf("FaceNotPresent = %+v", r)
	}
	if p := must(c.FaceCapabilities(ctx))(t); !p.Suggest || p.EditOccurrences {
		t.Errorf("FaceCapabilities = %+v", p)
	}
	ms, err := c.MoveFaceAppearances(ctx, 5, []FaceMove{{HostType: KindVideo, HostID: 8, Everything: true}, {HostType: KindImage, HostID: 7, GroupKeys: []string{"g"}}}, 9)
	if len(ms) != 2 || err == nil || err.Error() != "cove: face appearances in image 7: no" {
		t.Errorf("MoveFaceAppearances = %+v, %v; want both outcomes and the one error", ms, err)
	}
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/faces/batch/delete", `{"faceIds":[1,2]}`},
		{"POST", "/api/faces/batch/link", `{"performerId":9,"faceIds":[],"rejectFaceIds":[2],"reviewCategory":"ready"}`},
		{"POST", "/api/faces/batch/link-top-suggestion", `{"faceIds":[3],"linkConflicting":true,"mergeConflicting":true}`},
		{"POST", "/api/faces/5/split", `{"hostType":"video","hostId":8,"groupKeys":["g"]}`},
		{"POST", "/api/faces/5/not-present", `{"hostType":"image","hostId":7}`},
		{"GET", "/api/faces/capabilities", ""},
		{"POST", "/api/faces/5/move-appearances", `{"moves":[{"hostType":"video","hostId":8},{"hostType":"image","hostId":7,"groupKeys":["g"]}],"performerId":9}`},
	})
	u, _ := replier(t, 501, `{"error":"No installed extension"}`)
	if _, err := u.FaceTracks(ctx, 5, KindVideo, 8); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("501 = %v, want ErrUnsupported", err)
	}
}
