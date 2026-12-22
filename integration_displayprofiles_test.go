//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestIntegrationDisplayProfiles(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	video := rigVideos(t, c, 1)[0].ID
	name := "cove-go-it-" + randHex(3)
	for _, s := range []SegmentCreate{
		{StartSec: 0, EndSec: ptr(1.0), Kind: name, Title: name},
		{StartSec: 2, EndSec: ptr(3.0), Kind: name, Title: name},
	} {
		seg := must(c.CreateSegment(ctx, video, s))(t)
		t.Cleanup(func() { _ = c.DeleteSegment(context.Background(), video, seg.ID) })
	}
	// mine keeps the spans of this test's own segments.
	mine := func(ss []Span) (out []Span) {
		for _, s := range ss {
			if s.Kind != nil && *s.Kind == name {
				out = append(out, s)
			}
		}
		return out
	}

	p := must(c.CreateDisplayProfile(ctx, DisplayProfileCreate{Name: name, Description: "d"}))(t)
	t.Cleanup(func() { _ = c.DeleteDisplayProfile(context.Background(), p.ID) })
	if p.UserID == nil || p.IsSystem || !p.IsDefault || p.CreatedAt.IsZero() {
		t.Errorf("first own profile = %+v, want the user's default", p)
	}
	second := must(c.CreateDisplayProfile(ctx, DisplayProfileCreate{Name: name + " 2"}))(t)
	t.Cleanup(func() { _ = c.DeleteDisplayProfile(context.Background(), second.ID) })
	if second.IsDefault {
		t.Error("the second profile became the default")
	}
	if d := must(c.SetDefaultDisplayProfile(ctx, second.ID))(t); !d.IsDefault {
		t.Errorf("SetDefaultDisplayProfile = %+v", d)
	}
	if set := must(c.VideoSpans(ctx, video, 0))(t); set.ProfileID != second.ID || len(mine(set.Spans)) != 2 {
		t.Errorf("spans without rules = %+v", set)
	}
	noErr(t, c.DeleteDisplayProfile(ctx, second.ID))
	if g := must(c.GetDisplayProfile(ctx, p.ID))(t); !g.IsDefault {
		t.Error("the remaining profile is not the default")
	}
	if u := must(c.UpdateDisplayProfile(ctx, p.ID, DisplayProfileUpdate{Name: ptr(name + " b")}))(t); u.Name != name+" b" || u.Description == nil || *u.Description != "d" {
		t.Errorf("renamed profile = %+v", u)
	}
	if u := must(c.UpdateDisplayProfile(ctx, p.ID, DisplayProfileUpdate{Description: ptr("")}))(t); u.Description != nil || u.Name != name+" b" {
		t.Errorf("cleared description = %+v", u)
	}

	ps := must(c.DisplayProfiles(ctx))(t)
	builtIn := slices.IndexFunc(ps, func(x DisplayProfile) bool { return x.IsSystem })
	if ps[0].ID != p.ID || builtIn < 0 {
		t.Fatalf("DisplayProfiles = %+v", ps)
	}
	var he *HTTPError
	if err := c.DeleteDisplayProfile(ctx, ps[builtIn].ID); !errors.As(err, &he) || he.StatusCode != 403 {
		t.Errorf("deleting a built-in profile = %v, want a 403", err)
	}

	join := DisplayRuleCreate{Kind: name, MergeGapSec: ptr(5.0), MinConfidence: nil, ColorOverride: "#00ff00", Lane: ptr(2)}
	if ss := mine(must(c.PreviewDisplayRules(ctx, video, []DisplayRuleCreate{join}))(t)); len(ss) != 1 || ss[0].EndSec != 3 {
		t.Errorf("preview = %+v, want one joined span", ss)
	}
	// Without priorities a preview takes the first of equals.
	if ss := mine(must(c.PreviewDisplayRules(ctx, video, []DisplayRuleCreate{{Kind: name, Hidden: true}, join}))(t)); len(ss) != 0 {
		t.Errorf("preview with a hiding rule first = %+v", ss)
	}
	r := must(c.CreateDisplayRule(ctx, p.ID, join))(t)
	if !r.Visible || *r.Lane != 2 || *r.MergeGapSec != 5 || *r.ColorOverride != "#00ff00" {
		t.Errorf("CreateDisplayRule = %+v", r)
	}
	if ss := mine(must(c.VideoSpans(ctx, video, p.ID))(t).Spans); len(ss) != 1 || *ss[0].Lane != 2 {
		t.Errorf("spans under the rule = %+v", ss)
	}
	def := r.Definition()
	def.Hidden = true
	if u := must(c.UpdateDisplayRule(ctx, p.ID, r.ID, def.DisplayRuleCreate))(t); u.Visible || *u.Lane != 2 {
		t.Errorf("UpdateDisplayRule = %+v", u)
	}
	if ss := mine(must(c.VideoSpans(ctx, video, p.ID))(t).Spans); len(ss) != 0 {
		t.Errorf("hidden segments still show: %+v", ss)
	}
	noErr(t, c.CreateDisplayRules(ctx, p.ID, []DisplayRuleCreate{{Kind: "a", Priority: ptr(9)}, {Kind: "b"}}))
	rs := must(c.DisplayRules(ctx, p.ID))(t)
	if len(rs) != 3 || *rs[0].Kind != "a" {
		t.Fatalf("DisplayRules = %+v", rs)
	}

	cur := must(c.GetDisplayProfile(ctx, p.ID))(t)
	if cur.Version <= p.Version {
		t.Errorf("version %d after rule changes, was %d", cur.Version, p.Version)
	}
	same := []DisplayRuleDefinition{rs[0].Definition(), rs[1].Definition(), rs[2].Definition()}
	if s := must(c.ReplaceDisplayRules(ctx, p.ID, cur.Version, same))(t); s.Changed || len(s.Rules) != 3 {
		t.Errorf("saving the same rules = %+v", s)
	}
	s := must(c.ReplaceDisplayRules(ctx, p.ID, cur.Version, []DisplayRuleDefinition{same[0], {DisplayRuleCreate: DisplayRuleCreate{Kind: "c"}}}))(t)
	if !s.Changed || len(s.Rules) != 2 || s.Rules[0].ID != rs[0].ID || s.Profile.Version <= cur.Version {
		t.Errorf("ReplaceDisplayRules = %+v", s)
	}
	if _, err := c.ReplaceDisplayRules(ctx, p.ID, cur.Version, same[:1]); !errors.Is(err, ErrConflict) {
		t.Errorf("an old version = %v, want ErrConflict", err)
	}
	noErr(t, c.DeleteDisplayRule(ctx, p.ID, rs[0].ID))
	if err := c.DeleteDisplayRule(ctx, p.ID, rs[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting a rule twice = %v, want ErrNotFound", err)
	}

	noErr(t, c.DeleteDisplayProfile(ctx, p.ID))
	if set := must(c.VideoSpans(ctx, video, 0))(t); set.ProfileID == p.ID {
		t.Error("a deleted profile is still the default")
	}
}

func TestIntegrationDisplayRuleEdges(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	video := rigVideos(t, c, 1)[0].ID
	name := "cove-go-it-" + randHex(3)
	tag := must(c.CreateTag(ctx, TagCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteTag(context.Background(), tag.ID) })
	for _, s := range []SegmentCreate{
		{StartSec: 0, EndSec: ptr(1.0), Kind: name, Title: name},
		{StartSec: 1, EndSec: ptr(2.0), Kind: name, Title: name},
	} {
		seg := must(c.CreateSegment(ctx, video, s))(t)
		t.Cleanup(func() { _ = c.DeleteSegment(context.Background(), video, seg.ID) })
	}
	p := must(c.CreateDisplayProfile(ctx, DisplayProfileCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteDisplayProfile(context.Background(), p.ID) })
	mine := func() (n int) {
		for _, s := range must(c.VideoSpans(ctx, video, p.ID))(t).Spans {
			if s.Kind != nil && *s.Kind == name {
				n++
			}
		}
		return n
	}

	if n := mine(); n != 1 {
		t.Errorf("two touching segments show as %d spans, want one", n)
	}
	_ = must(c.CreateDisplayRule(ctx, p.ID, DisplayRuleCreate{TagID: tag.ID, Hidden: true}))(t)
	if n := mine(); n != 1 {
		t.Errorf("a rule for another tag left %d spans, want one", n)
	}
	noErr(t, c.DeleteTag(ctx, tag.ID))
	if rs := must(c.DisplayRules(ctx, p.ID))(t); len(rs) != 1 || rs[0].TagID != nil {
		t.Errorf("rules after deleting the tag = %+v, want one without a tag", rs)
	}
	// Cove keeps the old rules in memory until one of the profile changes.
	_ = must(c.CreateDisplayRule(ctx, p.ID, DisplayRuleCreate{Kind: name + " other"}))(t)
	if n := mine(); n != 0 {
		t.Errorf("the rule left without a tag shows %d spans, want it to hide all", n)
	}
}
