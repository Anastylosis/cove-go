package cove

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type reqCase struct{ method, path, body string }

func wantReqs(t *testing.T, got []recorded, want []reqCase) {
	t.Helper()
	for i, w := range want {
		wantReq(t, got, i, w.method, w.path, w.body)
	}
	if len(got) != len(want) {
		t.Errorf("%d requests, want %d", len(got), len(want))
	}
}

func TestUserRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":7,"username":"ann","roles":["Member"],"uiPreferences":{"renderMarkdown":true},"token":"inv-1","url":"http://h/invite?token=inv-1","expiresAt":"2026-01-02T03:04:05Z"}`)
	if u := must(c.GetUser(ctx, 7))(t); u.Username != "ann" || u.Roles[0] != "Member" || u.UIPreferences["renderMarkdown"] != true {
		t.Errorf("GetUser = %+v", u)
	}
	_ = must(c.CreateUser(ctx, UserCreate{Username: "ann", Password: "pw", Roles: []string{"Member"}}))(t)
	_ = must(c.UpdateUser(ctx, 7, UserUpdate{Email: ptr(""), IsActive: ptr(false)}))(t)
	_ = must(c.ClearUserRoles(ctx, 7))(t)
	_ = must(c.SetUserRoles(ctx, 7, "Admin"))(t)
	noErr(t, c.SetUserPassword(ctx, 7, "pw2"))
	noErr(t, c.UnlockUser(ctx, 7))
	if i := must(c.CreateInvite(ctx, InviteCreate{Email: "a@b.test"}))(t); i.Token != "inv-1" || i.ExpiresAt.IsZero() {
		t.Errorf("CreateInvite = %+v", i)
	}
	_ = must(c.InviteUser(ctx, 7))(t)
	noErr(t, c.RemoveUserExternalLink(ctx, 7, 3))
	noErr(t, c.DeleteUser(ctx, 7))
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/users/7", ""},
		{"POST", "/api/users", `{"username":"ann","password":"pw","roles":["Member"]}`},
		{"PUT", "/api/users/7", `{"email":"","isActive":false}`},
		{"POST", "/api/users/7/roles", `{"roles":[]}`},
		{"POST", "/api/users/7/roles", `{"roles":["Admin"]}`},
		{"POST", "/api/users/7/password", `{"newPassword":"pw2"}`},
		{"POST", "/api/users/7/unlock", ""},
		{"POST", "/api/users/invite", `{"email":"a@b.test"}`},
		{"POST", "/api/users/7/invite", ""},
		{"DELETE", "/api/users/7/external-links/3", ""},
		{"DELETE", "/api/users/7", ""},
	})
	if _, err := c.CreateUser(ctx, UserCreate{Username: "ann"}); err == nil {
		t.Error("a user without a password accepted")
	}
	if _, err := c.SetUserRoles(ctx, 7); err == nil {
		t.Error("no roles accepted")
	}
	none, _ := replier(t, 204, "")
	if _, err := none.ClearUserRoles(ctx, 9); !errors.Is(err, ErrNotFound) {
		t.Errorf("roles of a missing user = %v", err)
	}

	l, gotL := replier(t, 200, `[{"id":7,"username":"ann","providerLabel":"P"}]`)
	if us := must(l.Users(ctx))(t); len(us) != 1 || us[0].ID != 7 {
		t.Errorf("Users = %+v", us)
	}
	if ls := must(l.UserExternalLinks(ctx, 7))(t); len(ls) != 1 || ls[0].ProviderLabel != "P" {
		t.Errorf("UserExternalLinks = %+v", ls)
	}
	wantReqs(t, *gotL, []reqCase{{"GET", "/api/users", ""}, {"GET", "/api/users/7/external-links", ""}})
}

func TestRoleRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":4,"name":"R","permissions":["videos.read"],"entityKind":"video","entityId":"9","effect":"deny"}`)
	if r := must(c.GetRole(ctx, 4))(t); r.Name != "R" || r.Permissions[0] != "videos.read" {
		t.Errorf("GetRole = %+v", r)
	}
	_ = must(c.CreateRole(ctx, RoleCreate{Name: "R", Permissions: []string{"videos.read"}}))(t)
	_ = must(c.UpdateRole(ctx, 4, RoleUpdate{Permissions: []string{}}))(t)
	noErr(t, c.DeleteRole(ctx, 4))
	_ = must(c.CreateContentRule(ctx, ContentRuleCreate{RoleID: 4, EntityKind: KindVideo, Effect: EffectDeny, ScopeKind: ScopeAll, AppliesTo: AppliesToRead}))(t)
	_ = must(c.UpdateContentRule(ctx, 5, ContentRuleUpdate{Effect: ptr(EffectAllow)}))(t)
	_ = must(c.UpdateContentRule(ctx, 5, ContentRuleUpdate{ScopeKind: ptr(ScopeAll), ScopeValue: ptr("")}))(t)
	noErr(t, c.DeleteContentRule(ctx, 5))
	if o := must(c.CreateAccessOverride(ctx, AccessOverrideCreate{RoleID: 4, EntityKind: KindVideo, EntityID: 9, Effect: EffectDeny, AppliesTo: AppliesToAll}))(t); o.EntityID != "9" {
		t.Errorf("CreateAccessOverride = %+v", o)
	}
	noErr(t, c.DeleteAccessOverride(ctx, 6))
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/roles/4", ""},
		{"POST", "/api/roles", `{"name":"R","permissions":["videos.read"]}`},
		{"PUT", "/api/roles/4", `{"permissions":[]}`},
		{"DELETE", "/api/roles/4", ""},
		{"POST", "/api/content-rules", `{"roleId":4,"entityKind":"video","effect":"deny","scopeKind":"all","scopeValue":"","appliesTo":"read"}`},
		{"PUT", "/api/content-rules/5", `{"effect":"allow"}`},
		{"PUT", "/api/content-rules/5", `{"scopeKind":"all","scopeValue":"{}"}`},
		{"DELETE", "/api/content-rules/5", ""},
		{"POST", "/api/content-rules/overrides", `{"roleId":4,"entityKind":"video","entityId":"9","effect":"deny","appliesTo":"all"}`},
		{"DELETE", "/api/content-rules/overrides/6", ""},
	})
	if _, err := c.CreateRole(ctx, RoleCreate{Name: " "}); err == nil {
		t.Error("a nameless role accepted")
	}

	l, gotL := replier(t, 200, `[{"id":4,"key":"videos.read","dangerous":true}]`)
	_ = must(l.Roles(ctx))(t)
	if ps := must(l.Permissions(ctx))(t); ps[0].Key != "videos.read" || !ps[0].Dangerous {
		t.Errorf("Permissions = %+v", ps)
	}
	_ = must(l.ContentRules(ctx, 0))(t)
	_ = must(l.ContentRules(ctx, 4))(t)
	_ = must(l.AccessOverrides(ctx, 4, KindVideo))(t)
	wantReqs(t, *gotL, []reqCase{
		{"GET", "/api/roles", ""}, {"GET", "/api/roles/permissions", ""}, {"GET", "/api/content-rules", ""},
		{"GET", "/api/content-rules?roleId=4", ""}, {"GET", "/api/content-rules/overrides?entityKind=video&roleId=4", ""},
	})
}

func TestShareLinkAndAuditRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":"6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b","plaintextToken":"cove_share_x","entityIds":["1"],"items":[{"id":3,"action":"user.create"}],"totalCount":1}`)
	s := must(c.CreateShareLink(ctx, ShareLinkCreate{EntityKind: KindVideo, EntityIDs: []int{1, 2}, ExpiresAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Password: "pw"}))(t)
	if s.Token != "cove_share_x" || s.EntityIDs[0] != "1" {
		t.Errorf("CreateShareLink = %+v", s)
	}
	noErr(t, c.RevokeShareLink(ctx, s.ID))
	es, total, err := c.AuditEvents(ctx, AuditFilter{ActionPrefix: "user.", ActorID: 1, Outcome: "fail"}, ListOptions{Page: 2, PerPage: 10})
	if err != nil || total != 1 || es[0].Action != "user.create" {
		t.Errorf("AuditEvents = %+v, %d, %v", es, total, err)
	}
	_, _, _ = c.AuditEvents(ctx, AuditFilter{}, ListOptions{})
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/share-links", `{"entityIds":["1","2"],"entityKind":"video","expiresAt":"2026-01-02T03:04:05Z","password":"pw"}`},
		{"DELETE", "/api/share-links/" + s.ID, ""},
		{"GET", "/api/audit?action=user.&actor=1&outcome=fail&page=2&perPage=10", ""},
		{"GET", "/api/audit?page=1&perPage=200", ""},
	})
	if _, err := c.CreateShareLink(ctx, ShareLinkCreate{EntityKind: KindVideo}); err == nil {
		t.Error("an empty share link accepted")
	}
	l, gotL := replier(t, 200, `[{"id":"a","viewCount":2,"revoked":true}]`)
	if ls := must(l.ShareLinks(ctx))(t); ls[0].ViewCount != 2 || !ls[0].Revoked {
		t.Errorf("ShareLinks = %+v", ls)
	}
	wantReqs(t, *gotL, []reqCase{{"GET", "/api/share-links", ""}})
}

func TestSignInRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"token":"jwt-1","refreshToken":"ref-1","valid":true,"username":"ann","providerLabel":"P","renderMarkdown":true}`)
	if s := must(c.RedeemSetupToken(ctx, "set-1", "", "pw"))(t); s.Token != "jwt-1" {
		t.Errorf("RedeemSetupToken = %+v", s)
	}
	_ = must(c.RedeemInvite(ctx, "inv-1", "ann", "pw"))(t)
	if i := must(c.InviteInfo(ctx, "inv 1"))(t); !i.Valid || *i.Username != "ann" {
		t.Errorf("InviteInfo = %+v", i)
	}
	noErr(t, c.ChangePassword(ctx, "old", "new"))
	noErr(t, c.RevokeSessions(ctx))
	if p := must(c.SetUIPreferences(ctx, UIPreferences{"renderMarkdown": true}))(t); p["renderMarkdown"] != true {
		t.Errorf("SetUIPreferences = %+v", p)
	}
	_ = must(c.RedeemLoginCode(ctx, "code"))(t)
	if p := must(c.PreviewExternalLink(ctx, "code"))(t); p.ProviderLabel != "P" {
		t.Errorf("PreviewExternalLink = %+v", p)
	}
	_ = must(c.ConfirmExternalLink(ctx, "code"))(t)
	noErr(t, c.CancelExternalLink(ctx, "code"))
	noErr(t, c.RemoveExternalLink(ctx, 3))
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/auth/setup-token-redeem", `{"password":"pw","token":"set-1"}`},
		{"POST", "/api/auth/invite-redeem", `{"password":"pw","token":"inv-1","username":"ann"}`},
		{"GET", "/api/auth/invite-info?token=inv+1", ""},
		{"POST", "/api/auth/change-password", `{"currentPassword":"old","newPassword":"new"}`},
		{"POST", "/api/auth/revoke-sessions", ""},
		{"PUT", "/api/auth/me/ui-preferences", `{"renderMarkdown":true}`},
		{"POST", "/api/auth/external/redeem", `{"code":"code"}`},
		{"POST", "/api/auth/external/links/preview", `{"code":"code"}`},
		{"POST", "/api/auth/external/links/confirm", `{"code":"code"}`},
		{"POST", "/api/auth/external/links/cancel", `{"code":"code"}`},
		{"DELETE", "/api/auth/external/links/3", ""},
	})
	if _, err := c.RedeemInvite(ctx, "", "ann", "pw"); err == nil {
		t.Error("an empty invitation accepted")
	}
	l, gotL := replier(t, 200, `[{"id":"3","label":"L"}]`)
	if ms := must(l.LoginMethods(ctx))(t); ms[0].Label != "L" {
		t.Errorf("LoginMethods = %+v", ms)
	}
	n, gotN := replier(t, 200, `[{"id":3,"providerLabel":"P"}]`)
	_ = must(n.ExternalLinks(ctx))(t)
	wantReqs(t, *gotL, []reqCase{{"GET", "/api/auth/external/providers", ""}})
	wantReqs(t, *gotN, []reqCase{{"GET", "/api/auth/external/links", ""}})
}

// Passwords and tokens sent or received must not come back in an error.
func TestAccountSecretsStayOutOfErrors(t *testing.T) {
	ctx := context.Background()
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad s3cret-pw and s3cret-tok"}`))
	})
	for name, err := range map[string]error{
		"CreateUser":      second(c.CreateUser(ctx, UserCreate{Username: "a", Password: "s3cret-pw"})),
		"SetUserPassword": c.SetUserPassword(ctx, 1, "s3cret-pw"),
		"RedeemInvite":    second(c.RedeemInvite(ctx, "s3cret-tok", "", "s3cret-pw")),
		"InviteInfo":      second(c.InviteInfo(ctx, "s3cret-tok")),
		"ChangePassword":  c.ChangePassword(ctx, "s3cret-pw", "s3cret-tok"),
	} {
		if err == nil || strings.Contains(err.Error(), "s3cret-pw") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := second(c.InviteInfo(ctx, "s3cret-tok")); strings.Contains(err.Error(), "s3cret-tok") {
		t.Errorf("the token in %v", err)
	}
}

func second[T any](_ T, err error) error { return err }

// The path carries the token, and both a failed request and an answer that is
// not JSON name the path.
func TestInviteTokenStaysOutOfErrors(t *testing.T) {
	html, _ := replier(t, 200, `<html>`)
	for name, c := range map[string]*Client{"html": html, "refused": NewClient("http://127.0.0.1:1")} {
		if err := second(c.InviteInfo(context.Background(), "s3cret-tok")); err == nil || strings.Contains(err.Error(), "s3cret-tok") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestChangePasswordKeepsTheLoginWorking(t *testing.T) {
	ctx := context.Background()
	var logins []string
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			b, _ := io.ReadAll(r.Body)
			logins = append(logins, string(b))
		}
		_, _ = w.Write([]byte(`{"token":"jwt"}`))
	})
	c := NewClient(srv.baseURL, WithLogin("ann", "old-password"))
	noErr(t, c.ChangePassword(ctx, "old-password", "new-password"))
	_ = must(c.GetVideo(ctx, 1))(t)
	if len(logins) != 2 || !strings.Contains(logins[0], "old-password") || !strings.Contains(logins[1], "new-password") {
		t.Errorf("logins = %v", logins)
	}
}
