//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
)

var signIns []time.Time

// signInTurn waits until n more requests for a session fit Cove's limit of ten
// in 15 seconds.
func signInTurn(n int) {
	recent := func() int {
		signIns = slices.DeleteFunc(signIns, func(at time.Time) bool { return time.Since(at) > 16*time.Second })
		return len(signIns)
	}
	for recent()+n > 10 {
		time.Sleep(250 * time.Millisecond)
	}
	for range n {
		signIns = append(signIns, time.Now())
	}
}

func serverURL() string {
	if u := os.Getenv("COVE_URL"); u != "" {
		return u
	}
	return "http://localhost:5074"
}

func TestIntegrationUsersAndRoles(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	signInTurn(5)
	name := "cove-go-it-" + randHex(3)

	perms := must(c.Permissions(ctx))(t)
	if !slices.ContainsFunc(perms, func(p Permission) bool { return p.Key == "videos.read" }) {
		t.Errorf("no videos.read among %d permissions", len(perms))
	}
	role := must(c.CreateRole(ctx, RoleCreate{Name: name, Description: "for a test", Permissions: []string{"videos.read"}}))(t)
	t.Cleanup(func() { _ = c.DeleteRole(context.Background(), role.ID) })
	if r := must(c.UpdateRole(ctx, role.ID, RoleUpdate{Permissions: []string{"videos.read", "tags.read"}}))(t); len(r.Permissions) != 2 || *r.Description != "for a test" {
		t.Errorf("updated role = %+v", r)
	}

	pw := "Pw-" + randHex(12)
	u := must(c.CreateUser(ctx, UserCreate{Username: name, Password: pw, DisplayName: "D", Email: "it@cove.test", Roles: []string{name}}))(t)
	t.Cleanup(func() { _ = c.DeleteUser(context.Background(), u.ID) })
	if u.Username != name || !u.IsActive || !u.HasPassword || !slices.Equal(u.Roles, []string{name}) {
		t.Errorf("created user = %+v", u)
	}
	if got := must(c.UpdateUser(ctx, u.ID, UserUpdate{Email: ptr("")}))(t); got.Email != nil || *got.DisplayName != "D" {
		t.Errorf("updated user = %+v", got)
	}
	if us := must(c.Users(ctx))(t); !slices.ContainsFunc(us, func(x User) bool { return x.ID == u.ID }) {
		t.Error("the user is not listed")
	}
	if rs := must(c.Roles(ctx))(t); !slices.ContainsFunc(rs, func(r Role) bool { return r.ID == role.ID }) {
		t.Error("the role is not listed")
	}
	if got := must(c.GetRole(ctx, role.ID))(t); got.UserCount != 1 {
		t.Errorf("role = %+v, want one user", got)
	}
	if ls := must(c.UserExternalLinks(ctx, u.ID))(t); len(ls) != 0 {
		t.Errorf("external links = %+v", ls)
	}
	noErr(t, c.UnlockUser(ctx, u.ID))

	itContentRules(t, c, role.ID)
	itOwnAccount(t, c, u, pw)

	if got := must(c.SetUserRoles(ctx, u.ID, "Guest", name))(t); len(got.Roles) != 2 {
		t.Errorf("roles after setting two = %v", got.Roles)
	}
	if _, err := c.ClearUserRoles(ctx, 1<<30); !errors.Is(err, ErrNotFound) {
		t.Errorf("roles of a missing user = %v", err)
	}
	if got := must(c.ClearUserRoles(ctx, u.ID))(t); len(got.Roles) != 0 {
		t.Errorf("roles after emptying = %v", got.Roles)
	}
	es, total, err := c.AuditEvents(ctx, AuditFilter{ActionPrefix: "user."}, ListOptions{PerPage: 5})
	if err != nil || total == 0 || len(es) == 0 || es[0].Action == "" || es[0].At.IsZero() {
		t.Errorf("audit = %+v, %d, %v", es, total, err)
	}
	noErr(t, c.DeleteUser(ctx, u.ID))
	if _, err := c.GetUser(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted user = %v", err)
	}
	noErr(t, c.DeleteRole(ctx, role.ID))
	if _, err := c.GetRole(ctx, role.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted role = %v", err)
	}
}

func itContentRules(t *testing.T, c *Client, roleID int) {
	t.Helper()
	ctx := context.Background()
	video := rigVideos(t, c, 1)[0].ID
	r := must(c.CreateContentRule(ctx, ContentRuleCreate{RoleID: roleID, EntityKind: KindVideo, Effect: EffectDeny, ScopeKind: ScopeAll, AppliesTo: AppliesToWrite}))(t)
	if got := must(c.UpdateContentRule(ctx, r.ID, ContentRuleUpdate{AppliesTo: ptr(AppliesToRead)}))(t); got.AppliesTo != AppliesToRead || got.Effect != EffectDeny {
		t.Errorf("updated rule = %+v", got)
	}
	_ = must(c.UpdateContentRule(ctx, r.ID, ContentRuleUpdate{ScopeKind: ptr(ScopeAll), ScopeValue: ptr("")}))(t)
	if rs := must(c.ContentRules(ctx, roleID))(t); len(rs) != 1 || rs[0].EntityKind != KindVideo {
		t.Errorf("rules = %+v", rs)
	}
	noErr(t, c.DeleteContentRule(ctx, r.ID))
	o := must(c.CreateAccessOverride(ctx, AccessOverrideCreate{RoleID: roleID, EntityKind: KindVideo, EntityID: video, Effect: EffectAllow, AppliesTo: AppliesToRead}))(t)
	if os := must(c.AccessOverrides(ctx, roleID, KindVideo))(t); len(os) != 1 || os[0].ID != o.ID {
		t.Errorf("overrides = %+v", os)
	}
	noErr(t, c.DeleteAccessOverride(ctx, o.ID))
	if rs, os := must(c.ContentRules(ctx, roleID))(t), must(c.AccessOverrides(ctx, roleID, ""))(t); len(rs)+len(os) != 0 {
		t.Errorf("left: %+v %+v", rs, os)
	}
}

// itOwnAccount signs in as the user and changes its password and preferences.
func itOwnAccount(t *testing.T, c *Client, u *User, pw string) {
	t.Helper()
	ctx := context.Background()
	s := must(NewClient(serverURL()).Login(ctx, u.Username, pw))(t)
	me := NewClient(serverURL(), WithAPIToken(s.Token))
	if m := must(me.Me(ctx))(t); m.User.Username != u.Username || !slices.Contains(m.Permissions, "tags.read") {
		t.Errorf("Me = %+v", m)
	}
	if p := must(me.SetUIPreferences(ctx, UIPreferences{"renderMarkdown": true}))(t); p["renderMarkdown"] != true {
		t.Errorf("saved preferences = %+v", p)
	}
	if m := must(me.Me(ctx))(t); m.User.UIPreferences["renderMarkdown"] != true {
		t.Errorf("read preferences = %+v", m.User.UIPreferences)
	}
	if ls := must(me.ExternalLinks(ctx))(t); len(ls) != 0 {
		t.Errorf("own external links = %+v", ls)
	}
	var he *HTTPError
	if err := me.ChangePassword(ctx, "wrong", "Pw-"+randHex(12)); !errors.As(err, &he) || he.Code != "INVALID_PASSWORD" {
		t.Errorf("a wrong current password = %v", err)
	}
	next := "Pw-" + randHex(12)
	noErr(t, me.ChangePassword(ctx, pw, next))
	if _, err := NewClient(serverURL()).RefreshSession(ctx, s.RefreshToken); err == nil {
		t.Error("the old session still refreshes after a password change")
	}
	noErr(t, c.SetUserPassword(ctx, u.ID, pw))
	s = must(NewClient(serverURL()).Login(ctx, u.Username, pw))(t)
	noErr(t, NewClient(serverURL(), WithAPIToken(s.Token)).RevokeSessions(ctx))
	if _, err := NewClient(serverURL()).RefreshSession(ctx, s.RefreshToken); err == nil {
		t.Error("a revoked session still refreshes")
	}
}

func TestIntegrationInvites(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	signInTurn(3)
	name := "cove-go-it-" + randHex(3)
	inv := must(c.CreateInvite(ctx, InviteCreate{Roles: []string{"Guest"}}))(t)
	t.Cleanup(func() {
		us, _ := c.Users(context.Background())
		for _, u := range us {
			if u.Username == name {
				_ = c.DeleteUser(context.Background(), u.ID)
			}
		}
	})
	if inv.Token == "" || inv.URL == "" || !inv.ExpiresAt.After(time.Now()) {
		t.Fatalf("invite = %+v", inv)
	}
	anon := NewClient(serverURL())
	if i := must(anon.InviteInfo(ctx, inv.Token))(t); !i.Valid || !i.UsernameRequired {
		t.Errorf("InviteInfo = %+v", i)
	}
	if s := must(anon.RedeemInvite(ctx, inv.Token, name, "Pw-"+randHex(12)))(t); s.Token == "" {
		t.Errorf("redeemed = %+v", s)
	}
	var he *HTTPError
	if _, err := anon.InviteInfo(ctx, inv.Token); !errors.As(err, &he) || he.StatusCode != 410 {
		t.Errorf("a used invitation = %v, want a 410", err)
	}
	us := must(c.Users(ctx))(t)
	i := slices.IndexFunc(us, func(u User) bool { return u.Username == name })
	if i < 0 {
		t.Fatal("no account from the invitation")
	}
	if again := must(c.InviteUser(ctx, us[i].ID))(t); again.Token == inv.Token {
		t.Error("InviteUser gave the same token")
	}
	noErr(t, c.DeleteUser(ctx, us[i].ID))
	if ms := must(anon.LoginMethods(ctx))(t); len(ms) != 0 {
		t.Errorf("login methods on the rig = %+v", ms)
	}
}

func TestIntegrationShareLinks(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	video := rigVideos(t, c, 1)[0].ID
	s := must(c.CreateShareLink(ctx, ShareLinkCreate{EntityKind: KindVideo, EntityIDs: []int{video}, ExpiresAt: time.Now().Add(time.Hour), Password: "pw-" + randHex(4)}))(t)
	t.Cleanup(func() { _ = c.RevokeShareLink(context.Background(), s.ID) })
	if s.Token == "" || !s.HasPassword || s.ExpiresAt == nil || s.EntityKind != KindVideo {
		t.Errorf("share link = %+v", s)
	}
	find := func() ShareLink {
		t.Helper()
		ls := must(c.ShareLinks(ctx))(t)
		i := slices.IndexFunc(ls, func(l ShareLink) bool { return l.ID == s.ID })
		if i < 0 {
			t.Fatal("the share link is not listed")
		}
		return ls[i]
	}
	if l := find(); l.Revoked || len(l.EntityIDs) != 1 {
		t.Errorf("listed = %+v", l)
	}
	noErr(t, c.RevokeShareLink(ctx, s.ID))
	if !find().Revoked {
		t.Error("not revoked")
	}
}
