//go:build integration_rw

package cove

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

type faceRig struct {
	*scratch
	t         *testing.T
	performer *Performer
	image     int
	name      string
}

func newFaceRig(t *testing.T) *faceRig {
	ctx := context.Background()
	s := newScratch(t)
	r := &faceRig{scratch: s, t: t, name: "cove-go-it-" + randHex(3)}
	r.image = s.image(ctx, r.name+".jpg").ID
	r.performer = must(s.c.CreatePerformer(ctx, PerformerCreate{Name: r.name}))(t)
	t.Cleanup(func() { _ = s.c.DeletePerformer(context.Background(), r.performer.ID) })
	return r
}

// face makes a face with one detection in the image.
func (r *faceRig) face(label string) (*Face, *Detection) {
	r.t.Helper()
	ctx := context.Background()
	f := must(r.c.CreateFace(ctx, FaceDefinition{Label: r.name + label, PrimarySourceKey: r.name}))(r.t)
	r.t.Cleanup(func() { _ = r.c.DeleteFace(context.Background(), f.ID) })
	d := must(r.c.CreateDetection(ctx, KindImage, r.image, DetectionDefinition{FrameWidth: 100, FrameHeight: 100, Class: "face", Score: 0.9,
		X: 0.1, Y: 0.1, W: 0.8, H: 0.8, RefKind: "face", RefID: int64(f.ID), SourceKey: r.name}))(r.t)
	return f, d
}

func TestIntegrationFaces(t *testing.T) {
	ctx := context.Background()
	r := newFaceRig(t)
	c := r.c
	a, d := r.face("-a")
	b, _ := r.face("-b")

	if g := must(c.GetFace(ctx, a.ID))(t); g.DetectionCount != 1 || g.ImageCount != 1 || *g.Label != r.name+"-a" || g.CreatedAt.IsZero() {
		t.Errorf("GetFace = %+v", g)
	}
	if fs := must(c.FindAllFaces(ctx, FaceFilter{LabelIncludes: r.name, Linked: ptr(false), Ignored: ptr(false), HasSuggestion: ptr(false)}))(t); len(fs) != 2 || fs[0].ID != a.ID {
		t.Errorf("FindAllFaces = %+v", fs)
	}
	if fs, n, err := c.FindFaces(ctx, FaceFilter{LabelIncludes: r.name}, ListOptions{Page: 2, PerPage: 1}); err != nil || n != 2 || len(fs) != 1 || fs[0].ID != b.ID {
		t.Errorf("FindFaces, page 2 = %+v, %d, %v", fs, n, err)
	}
	if ds := must(c.FaceDetections(ctx, a.ID))(t); len(ds) != 1 || ds[0].ID != d.ID {
		t.Errorf("FaceDetections = %+v", ds)
	}
	if as, n, err := c.FaceAppearances(ctx, a.ID, ListOptions{PerPage: 10}); err != nil || n != 1 || as[0].HostType != KindImage || as[0].HostID != r.image {
		t.Errorf("FaceAppearances = %+v, %d, %v", as, n, err)
	}
	if hs := must(c.FacesIn(ctx, KindImage, r.image))(t); len(hs) != 0 {
		t.Errorf("FacesIn found a face with only a detection: %+v", hs)
	}
	if ss, n, err := c.SimilarFaces(ctx, a.ID, SimilarFaceFilter{Path: "/", Linked: ptr(false), OtherPerformer: ptr(true), Rejected: ptr(false)}, ListOptions{PerPage: 5}); err != nil || n != 0 {
		t.Errorf("SimilarFaces without embeddings = %+v, %d, %v", ss, n, err)
	}

	// The link puts the performer on the image, and takes them off again.
	onImage := func() int {
		t.Helper()
		return len(must(c.GetImage(ctx, r.image))(t).Performers)
	}
	if f := must(c.LinkFace(ctx, a.ID, r.performer.ID, false))(t); f.PerformerID == nil || *f.PerformerName != r.name || onImage() != 1 {
		t.Errorf("LinkFace = %+v, %d performers on the image", f, onImage())
	}
	if fs := must(c.PerformerFaces(ctx, r.performer.ID))(t); len(fs) != 1 || fs[0].PerformerFaceIndex != 1 || fs[0].PerformerFaceCount != 1 {
		t.Errorf("PerformerFaces = %+v", fs)
	}
	if fs := must(c.FindAllFaces(ctx, FaceFilter{PerformerIDs: []int{r.performer.ID}, Linked: ptr(true)}))(t); len(fs) != 1 {
		t.Errorf("faces of the performer = %+v", fs)
	}
	if f := must(c.UnlinkFace(ctx, a.ID))(t); f.PerformerID != nil || onImage() != 0 {
		t.Errorf("UnlinkFace = %+v, %d performers on the image", f, onImage())
	}
	up := a.Definition()
	up.Label = ""
	if f := must(c.UpdateFace(ctx, a.ID, up))(t); f.Label != nil || *f.PrimarySourceKey != r.name {
		t.Errorf("UpdateFace = %+v", f)
	}
	if f := must(c.IgnoreFace(ctx, a.ID, true))(t); !f.Ignored {
		t.Errorf("IgnoreFace = %+v", f)
	}
	_ = must(c.IgnoreFace(ctx, a.ID, false))(t)

	// b goes into a, which takes its label, and comes back.
	if f := must(c.MergeFace(ctx, a.ID, b.ID))(t); f.ID != a.ID || f.DetectionCount != 2 {
		t.Errorf("MergeFace = %+v", f)
	}
	if g := must(c.GetFace(ctx, a.ID))(t); g.Label == nil || *g.Label != r.name+"-b" || g.DetectionCount != 2 {
		t.Errorf("the target = %+v", g)
	}
	if g := must(c.GetFace(ctx, b.ID))(t); g.MergedIntoFaceID == nil || *g.MergedIntoFaceID != a.ID {
		t.Errorf("the merged face = %+v", g)
	}
	if ms := must(c.MergedFaces(ctx, a.ID))(t); len(ms) != 1 || ms[0].ID != b.ID || !ms[0].CanUndo || ms[0].MergedAt == nil {
		t.Errorf("MergedFaces = %+v", ms)
	}
	if fs := must(c.FindAllFaces(ctx, FaceFilter{LabelIncludes: r.name}))(t); len(fs) != 1 {
		t.Errorf("a merged face is found: %+v", fs)
	}
	if _, err := c.LinkFace(ctx, b.ID, r.performer.ID, false); err == nil {
		t.Error("a merged face was linked")
	}
	if f := must(c.UndoFaceMerge(ctx, b.ID))(t); f.MergedIntoFaceID != nil {
		t.Errorf("UndoFaceMerge = %+v", f)
	}

	img := noiseJPEG(t)
	noErr(t, c.SetEntityImage(ctx, KindFace, a.ID, bytes.NewReader(img), "image/jpeg"))
	if got, _, err := c.EntityImage(ctx, KindFace, a.ID, 0); err != nil || !bytes.Equal(got, img) {
		t.Errorf("the face's image = %d bytes, %v", len(got), err)
	}
	if i := must(c.FaceDeleteImpact(ctx, a.ID))(t); i.DetectionCount != 1 || !i.HasCoverImage {
		t.Errorf("FaceDeleteImpact = %+v", i)
	}
	noErr(t, c.DeleteEntityImage(ctx, KindFace, a.ID))
	noErr(t, c.DeleteFace(ctx, a.ID))
	if _, err := c.GetDetection(ctx, KindImage, r.image, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the deleted face's detection = %v, want ErrNotFound", err)
	}
	job, err := c.DeleteFaces(ctx, []int{b.ID})
	waitJob(t, c, job, err)
	if _, err := c.GetFace(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a deleted face = %v, want ErrNotFound", err)
	}
}

func TestIntegrationFaceLinks(t *testing.T) {
	ctx := context.Background()
	r := newFaceRig(t)
	c := r.c
	a, _ := r.face("-a")
	b, _ := r.face("-b")
	n, _ := r.face("-n")
	res := must(c.LinkFaces(ctx, FaceLinks{PerformerID: r.performer.ID, FaceIDs: []int{a.ID, 1 << 30}, RejectIDs: []int{b.ID}}))(t)
	if len(res.Linked) != 1 || len(res.Rejected) != 1 || len(res.Skipped) != 1 || res.Skipped[0].FaceID != 1<<30 {
		t.Errorf("LinkFaces = %+v", res)
	}
	if res := must(c.LinkFaces(ctx, FaceLinks{PerformerID: r.performer.ID, FaceIDs: []int{b.ID}}))(t); len(res.Linked) != 0 || len(res.Skipped) != 1 {
		t.Errorf("a rejected face was linked: %+v", res)
	}
	if res := must(c.LinkFaces(ctx, FaceLinks{PerformerID: r.performer.ID, OverrideIDs: []int{b.ID}}))(t); len(res.Linked) != 1 {
		t.Errorf("an override = %+v", res)
	}
	if res := must(c.LinkTopSuggestions(ctx, FaceTopLinks{FaceIDs: []int{n.ID}}))(t); len(res.Succeeded) != 0 || len(res.Skipped) != 1 {
		t.Errorf("LinkTopSuggestions = %+v", res)
	}
	if ss := must(c.FaceSuggestions(ctx, n.ID, 5))(t); len(ss) != 0 {
		t.Errorf("FaceSuggestions = %+v", ss)
	}
	if f := must(c.DecideFaceSuggestion(ctx, n.ID, FaceDecision{PerformerID: r.performer.ID, Verdict: FaceReject}))(t); f.PerformerID != nil {
		t.Errorf("rejecting linked the face: %+v", f)
	}
	if f := must(c.DecideFaceSuggestion(ctx, n.ID, FaceDecision{PerformerID: r.performer.ID, Verdict: FaceAccept}))(t); f.PerformerID == nil {
		t.Errorf("accepting left the face unlinked: %+v", f)
	}
	_ = must(c.UnlinkFace(ctx, n.ID))(t)
	if _, err := c.CreatePerformerFromFace(ctx, n.ID, r.name, false); !errors.Is(err, ErrConflict) {
		t.Errorf("a taken name = %v, want ErrConflict", err)
	}
	f := must(c.CreatePerformerFromFace(ctx, n.ID, r.name+"-new", true))(t)
	if f.PerformerID == nil || *f.PerformerName != r.name+"-new" {
		t.Fatalf("CreatePerformerFromFace = %+v", f)
	}
	p := must(c.GetPerformer(ctx, *f.PerformerID))(t)
	t.Cleanup(func() { _ = c.DeletePerformer(context.Background(), p.ID) })
	if p.ImagePath == nil {
		t.Error("the performer did not get the face as image")
	}
	// Only recorded appearances are looked at here: see DeleteFace.
	noErr(t, c.DeleteFace(ctx, n.ID))
	left := false
	for _, x := range must(c.GetImage(ctx, r.image))(t).Performers {
		left = left || x.ID == p.ID
	}
	if !left {
		t.Error("deleting a face with only detections took its performer off the image: correct DeleteFace's comment")
	}
}

// The rig has no extension that edits faces.
func TestIntegrationFaceEditing(t *testing.T) {
	ctx := context.Background()
	r := newFaceRig(t)
	c := r.c
	f, _ := r.face("")
	if p := must(c.FaceCapabilities(ctx))(t); *p != (FaceCapabilities{}) {
		t.Fatalf("FaceCapabilities = %+v; this test needs a rig without face extensions", p)
	}
	for name, err := range map[string]error{
		"FaceTracks":          second(c.FaceTracks(ctx, f.ID, KindImage, r.image)),
		"SplitFace":           second(c.SplitFace(ctx, f.ID, KindImage, r.image, []string{"g"})),
		"FaceNotPresent":      second(c.FaceNotPresent(ctx, f.ID, KindImage, r.image)),
		"MoveFaceAppearances": second(c.MoveFaceAppearances(ctx, f.ID, []FaceMove{{HostType: KindImage, HostID: r.image, Everything: true}}, 0)),
	} {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s = %v, want ErrUnsupported", name, err)
		}
	}
}

func TestIntegrationFaceReview(t *testing.T) {
	ctx := context.Background()
	r := newFaceRig(t)
	c := r.c
	f, d := r.face("")
	found := false
	for _, u := range must(c.UnlinkedFaces(ctx, 100))(t) {
		found = found || u.ID == f.ID
	}
	if !found {
		t.Error("UnlinkedFaces lacks the new face")
	}
	if fs := must(c.AIRunFaces(ctx, time.Now().Add(-time.Hour), time.Now(), 5))(t); len(fs) != 0 {
		t.Errorf("AIRunFaces = %+v", fs)
	}
	_ = must(c.LinkFaces(ctx, FaceLinks{PerformerID: r.performer.ID, RejectIDs: []int{f.ID}}))(t)
	for cat, want := range map[FaceReviewCategory]int{FaceReviewRejected: 1, FaceReviewSuggested: 0, FaceReviewReady: 0, FaceReviewUnsure: 0,
		FaceReviewConflicts: 0, FaceReviewVisual: 0, FaceReviewSupported: 0, FaceReviewShared: 0, FaceReviewLimited: 0} {
		is, n, err := c.PerformerFaceReview(ctx, r.performer.ID, cat, FaceReviewFilter{}, ListOptions{PerPage: 5, Query: r.name})
		if err != nil || n != want || len(is) != want {
			t.Errorf("PerformerFaceReview %s = %+v, %d, %v", cat, is, n, err)
		}
	}

	if s := must(c.FaceImageSources(ctx, f.ID, []int{d.ID}))(t); s.Cover.Stored || len(s.Sources) != 1 || s.Sources[0].HostID != r.image {
		t.Errorf("FaceImageSources = %+v", s)
	}
	noErr(t, c.SetFaceCover(ctx, f.ID, d.ID))
	if s := must(c.FaceImageSources(ctx, f.ID, nil))(t); !s.Cover.Stored || !s.Cover.SourceOnFace || *s.Cover.DetectionID != d.ID || len(s.Sources) != 1 {
		t.Errorf("FaceImageSources after SetFaceCover = %+v", s)
	}
	if g := must(c.GetFace(ctx, f.ID))(t); g.CoverImageURL == nil {
		t.Error("the face has no cover")
	}
	if err := c.SetFaceCover(ctx, f.ID, 1<<30); err == nil {
		t.Error("a cover from a missing detection was set")
	}

	// Reviewing links needs an extension; the rig has none.
	doubt := FaceAssignment{ID: 1, FaceID: f.ID, Concern: ptr("mixed"), Version: ptr("v"), OtherPerformerID: ptr(1),
		Samples: []AssignmentSample{{AppearanceID: 1, Flagged: true}}}
	for name, err := range map[string]error{
		"HeldFaces":              second(c.HeldFaces(ctx, r.performer.ID)),
		"MergeHeldFace":          c.MergeHeldFace(ctx, r.performer.ID, f.ID, f.ID),
		"FaceAssignments":        third(c.FaceAssignments(ctx, 0, ListOptions{PerPage: 5})),
		"KeepFaceAssignment":     c.KeepFaceAssignment(ctx, r.performer.ID, 1),
		"MoveFaceAssignment":     second(c.MoveFaceAssignment(ctx, doubt)),
		"SeparateFaceAssignment": second(c.SeparateFaceAssignment(ctx, doubt, []int{1})),
		"ReassignFace":           second(c.ReassignFace(ctx, doubt, r.performer.ID)),
		"UnassignFace":           second(c.UnassignFace(ctx, doubt)),
	} {
		var he *HTTPError
		if !errors.As(err, &he) || he.StatusCode != 403 {
			t.Errorf("%s = %v, want 403", name, err)
		}
	}
}

// A purge of faces and tags reaches beyond its scope, as AIDataPurge says.
func TestIntegrationAIPurgeReach(t *testing.T) {
	ctx := context.Background()
	r := newFaceRig(t)
	c := r.c
	f, elsewhere := r.face("")
	im := r.scratch.image(ctx, r.name+"-2.jpg").ID
	tag := must(c.CreateTag(ctx, TagCreate{Name: r.name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	_ = must(c.UpdateImage(ctx, im, ImageUpdate{TagIDs: []int{tag.ID}}))(t)
	_ = must(c.CreateDetection(ctx, KindImage, im, DetectionDefinition{FrameWidth: 1, FrameHeight: 1, Class: "face", W: 1, H: 1,
		RefKind: "face", RefID: int64(f.ID), SourceKey: r.name + "-2"}))(t)
	here := AIDataScope{HostType: KindImage, HostID: im}
	if _, err := c.PurgeAIData(ctx, AIDataPurge{AIDataScope: AIDataScope{SourceKey: "ext:" + r.name, Kinds: []AIDataKind{AIEmbeddings}}}); err == nil {
		t.Error("purging an extension without runs was not refused")
	}

	if s := must(c.AIDataSummary(ctx, here))(t); s.Totals[AITagApplications] != 1 || s.Totals[AIFaces] != 1 {
		t.Errorf("AIDataSummary = %+v", s)
	}
	here.Kinds = []AIDataKind{AIFaces}
	if n := must(c.PurgeAIData(ctx, AIDataPurge{AIDataScope: here}))(t); n[AIFaces] != 1 || n[AIDetections] != 2 {
		t.Errorf("purging faces = %v", n)
	}
	if _, err := c.GetDetection(ctx, KindImage, r.image, elsewhere.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the face's detection in the other image = %v, want ErrNotFound", err)
	}
	here.Kinds = []AIDataKind{AITagApplications}
	if n := must(c.PurgeAIData(ctx, AIDataPurge{AIDataScope: here}))(t); n[AITagApplications] != 1 {
		t.Errorf("purging tags = %v", n)
	}
	if g := must(c.GetImage(ctx, im))(t); len(g.Tags) != 0 {
		t.Errorf("tags after the purge = %+v", g.Tags)
	}
}
