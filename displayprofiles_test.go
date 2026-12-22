package cove

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func TestDisplayProfileRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":5,"name":"Mine","description":"d","userId":1,"version":3,"createdAt":"2026-12-20T20:00:37.4480547Z"}`)
	if p := must(c.GetDisplayProfile(ctx, 5))(t); p.Name != "Mine" || *p.UserID != 1 || p.Version != 3 || p.CreatedAt.IsZero() {
		t.Errorf("GetDisplayProfile = %+v", p)
	}
	_ = must(c.CreateDisplayProfile(ctx, DisplayProfileCreate{Name: "Mine"}))(t)
	_ = must(c.UpdateDisplayProfile(ctx, 5, DisplayProfileUpdate{Name: ptr("Ours")}))(t)
	_ = must(c.UpdateDisplayProfile(ctx, 5, DisplayProfileUpdate{Description: ptr("")}))(t)
	_ = must(c.SetDefaultDisplayProfile(ctx, 5))(t)
	noErr(t, c.DeleteDisplayProfile(ctx, 5))
	const p = "/api/segment-display-profiles"
	wantReqs(t, *got, []reqCase{
		{"GET", p + "/5", ""},
		{"POST", p, `{"name":"Mine","isDefault":false}`},
		{"GET", p + "/5", ""},
		{"PUT", p + "/5", `{"name":"Ours","description":"d"}`},
		{"GET", p + "/5", ""},
		{"PUT", p + "/5", `{"name":"Mine","description":""}`},
		{"PUT", p + "/5/default", ""},
		{"DELETE", p + "/5", ""},
	})

	l, gotL := replier(t, 200, `[{"id":5}]`)
	if ps := must(l.DisplayProfiles(ctx))(t); len(ps) != 1 || ps[0].ID != 5 {
		t.Errorf("DisplayProfiles = %+v", ps)
	}
	if rs := must(l.DisplayRules(ctx, 5))(t); len(rs) != 1 || rs[0].ID != 5 {
		t.Errorf("DisplayRules = %+v", rs)
	}
	wantReqs(t, *gotL, []reqCase{{"GET", p, ""}, {"GET", p + "/5/rules", ""}})
}

func TestDisplayRuleRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":9,"kind":"tag","tagId":4,"visible":false,"minDurationSec":2,"changed":true,"profile":{"id":5,"version":4},"rules":[{"id":9}],"spans":[{"spanKey":"k"}]}`)
	r := must(c.CreateDisplayRule(ctx, 5, DisplayRuleCreate{Kind: "tag", TagID: 4, Hidden: true}))(t)
	if r.Visible || *r.TagID != 4 {
		t.Errorf("CreateDisplayRule = %+v", r)
	}
	def := r.Definition()
	def.Hidden = false
	_ = must(c.UpdateDisplayRule(ctx, 5, 9, def.DisplayRuleCreate))(t)
	noErr(t, c.CreateDisplayRules(ctx, 5, []DisplayRuleCreate{{}, {HostType: KindVideo, Priority: ptr(0)}}))
	if s := must(c.ReplaceDisplayRules(ctx, 5, 3, []DisplayRuleDefinition{def, {}}))(t); !s.Changed || s.Profile.Version != 4 || len(s.Rules) != 1 {
		t.Errorf("ReplaceDisplayRules = %+v", s)
	}
	noErr(t, c.DeleteDisplayRule(ctx, 5, 9))
	if ss := must(c.PreviewDisplayRules(ctx, 7, nil))(t); len(ss) != 1 || ss[0].Key != "k" {
		t.Errorf("PreviewDisplayRules = %+v", ss)
	}
	const p = "/api/segment-display-profiles"
	wantReqs(t, *got, []reqCase{
		{"POST", p + "/5/rules", `{"kind":"tag","tagId":4,"collapseToInstant":false,"visible":false}`},
		{"PUT", p + "/5/rules/9", `{"kind":"tag","tagId":4,"minDurationSec":2,"collapseToInstant":false,"visible":true}`},
		{"POST", p + "/5/rules/bulk", `[{"collapseToInstant":false,"visible":true},{"hostType":"video","collapseToInstant":false,"priority":0,"visible":true}]`},
		{"PUT", p + "/5/rules", `{"expectedVersion":3,"rules":[{"collapseToInstant":false,"id":9,"kind":"tag","minDurationSec":2,"tagId":4,"visible":true},{"collapseToInstant":false,"visible":true}]}`},
		{"DELETE", p + "/5/rules/9", ""},
		{"POST", p + "/preview", `{"rules":[],"videoId":7}`},
	})

	n := len(*got)
	for _, err := range []error{
		c.CreateDisplayRules(ctx, 5, nil),
		func() error { _, err := c.ReplaceDisplayRules(ctx, 5, 3, nil); return err }(),
		func() error { _, err := c.CreateDisplayProfile(ctx, DisplayProfileCreate{Name: " "}); return err }(),
		func() error {
			_, err := c.UpdateDisplayProfile(ctx, 5, DisplayProfileUpdate{Name: ptr("")})
			return err
		}(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

func TestDisplayRuleJSONRoundTrip(t *testing.T) {
	in := []DisplayRuleDefinition{
		{ID: 9, DisplayRuleCreate: DisplayRuleCreate{Kind: "tag", Hidden: true, Lane: ptr(2)}},
		{DisplayRuleCreate: DisplayRuleCreate{TagID: 5}},
	}
	b, err := json.Marshal(in)
	noErr(t, err)
	var out []DisplayRuleDefinition
	noErr(t, json.Unmarshal(b, &out))
	if !reflect.DeepEqual(in, out) {
		t.Errorf("%s came back as %+v", b, out)
	}
}
