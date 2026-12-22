package cove

import (
	"context"
	"testing"
	"time"
)

func TestFaceReviewRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `[{"id":5,"coverImageUrl":"/c?access_token=secret","evidence":{"faceId":5,"mainFaceId":6,"reason":"r"},"cover":"/h?access_token=secret","mainCover":"/m?access_token=secret"}]`)
	if fs := must(c.UnlinkedFaces(ctx, 0))(t); *fs[0].CoverImageURL != "/c" {
		t.Errorf("UnlinkedFaces = %+v", fs)
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("", 3600))
	_ = must(c.AIRunFaces(ctx, at, at.Add(time.Minute), 7))(t)
	if hs := must(c.HeldFaces(ctx, 9))(t); *hs[0].CoverURL != "/h" || *hs[0].MainCoverURL != "/m" || *hs[0].Evidence.MainFaceID != 6 {
		t.Errorf("HeldFaces = %+v", hs)
	}
	noErr(t, c.MergeHeldFace(ctx, 9, 6, 5))
	noErr(t, c.KeepFaceAssignment(ctx, 9, 3))
	noErr(t, c.SetFaceCover(ctx, 5, 8))
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/faces/review/unlinked", ""},
		{"GET", "/api/faces/review/ai-run?completedAt=2026-01-02T02%3A05%3A05Z&startedAt=2026-01-02T02%3A04%3A05Z&take=7", ""},
		{"GET", "/api/faces/review/performer/9/held", ""},
		{"POST", "/api/faces/5/review/performer/9/merge-held/6", ""},
		{"POST", "/api/faces/review/performer/9/assignments/3/keep", ""},
		{"POST", "/api/faces/5/cover/detection", `{"detectionId":8}`},
	})

	p, got := replier(t, 200, `{"items":[{"id":3,"faceId":5,"concern":"mixed","assignmentVersion":"v","otherPerformerId":4,"samples":[{"appearanceId":2,"flagged":true},{"appearanceId":7}],
		"face":{"id":5,"coverImageUrl":"/c?access_token=secret"},"distance":0.5,"support":{"similarity":0.9,"strong":true}}],"totalCount":4,
		"outcomes":[{"hostType":"video","hostId":8,"targetFaceId":6}],"cover":{"hasStoredCover":true,"detectionId":8},"sources":[{"detectionId":8,"hostType":"video"}],"id":5}`)
	is, n, err := p.PerformerFaceReview(ctx, 9, FaceReviewReady, FaceReviewFilter{Path: "/m"}, ListOptions{Page: 2, PerPage: 10, Query: "q"})
	noErr(t, err)
	if n != 4 || *is[0].Face.CoverImageURL != "/c" || *is[0].Distance != 0.5 || !is[0].Support.Strong {
		t.Errorf("PerformerFaceReview = %+v", is)
	}
	as, _, err := p.FaceAssignments(ctx, 9, ListOptions{})
	noErr(t, err)
	if !as[0].Samples[0].Flagged {
		t.Errorf("FaceAssignments = %+v", as)
	}
	_ = must(p.UnassignFace(ctx, as[0]))(t)
	_ = must(p.ReassignFace(ctx, as[0], 4))(t)
	if m := must(p.MoveFaceAssignment(ctx, as[0]))(t); *m[0].TargetFaceID != 6 {
		t.Errorf("MoveFaceAssignment = %+v", m)
	}
	_ = must(p.SeparateFaceAssignment(ctx, as[0], []int{2, 4}))(t)
	if s := must(p.FaceImageSources(ctx, 5, []int{8, 9}))(t); *s.Cover.DetectionID != 8 || s.Sources[0].HostType != KindVideo {
		t.Errorf("FaceImageSources = %+v", s)
	}
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/faces/review/performer/9?category=ready&page=2&path=%2Fm&perPage=10&q=q", ""},
		{"GET", "/api/faces/review/assignments?page=1&perPage=25&performerId=9", ""},
		{"POST", "/api/faces/5/link", `{"performerId":null,"assignmentFindingId":3,"assignmentVersion":"v"}`},
		{"POST", "/api/faces/5/link", `{"performerId":4,"assignmentFindingId":3,"assignmentVersion":"v"}`},
		{"POST", "/api/faces/5/assignments/3/move?appearanceIds=2&unlink=false", ""},
		{"POST", "/api/faces/5/assignments/3/move?appearanceIds=2&appearanceIds=4&unlink=true", ""},
		{"GET", "/api/faces/5/image-sources?detectionIds=8&detectionIds=9", ""},
	})
	sent := len(*got)
	for name, err := range map[string]error{
		"a run without an end":    second(p.AIRunFaces(ctx, at, time.Time{}, 0)),
		"a face not in doubt":     second(p.ReassignFace(ctx, FaceAssignment{ID: 3, FaceID: 5}, 4)),
		"unassign without an id":  second(p.UnassignFace(ctx, FaceAssignment{FaceID: 5, Concern: ptr("mixed"), Version: ptr("v")})),
		"separate without an id":  second(p.SeparateFaceAssignment(ctx, FaceAssignment{FaceID: 5}, []int{1})),
		"reassign to nobody":      second(p.ReassignFace(ctx, as[0], 0)),
		"no other performer":      second(p.MoveFaceAssignment(ctx, FaceAssignment{})),
		"no flagged sample":       second(p.MoveFaceAssignment(ctx, FaceAssignment{OtherPerformerID: ptr(4), Concern: ptr("mixed")})),
		"separate what":           second(p.SeparateFaceAssignment(ctx, as[0], nil)),
		"51 detections described": second(p.FaceImageSources(ctx, 5, make([]int, 51))),
	} {
		if err == nil {
			t.Errorf("%s was not refused", name)
		}
	}
	if len(*got) != sent {
		t.Error("a refused call was sent")
	}
}
