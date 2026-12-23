package cove

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAuthRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"token":"acc-1","refreshToken":"ref-1","username":"u","ownerExists":true,"plaintextToken":"cove_secret_1","id":"6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b","user":{"username":"u","kind":"apiToken"},"permissions":["videos.read"]}`)
	s := must(c.Login(ctx, "u", "pw-1"))(t)
	if s.Token != "acc-1" || s.RefreshToken != "ref-1" {
		t.Errorf("Login = %+v", s)
	}
	_ = must(c.RefreshSession(ctx, "ref-1"))(t)
	noErr(t, c.Logout(ctx, "ref-1"))
	if b := must(c.BootstrapStatus(ctx))(t); !b.OwnerExists {
		t.Errorf("BootstrapStatus = %+v", b)
	}
	_ = must(c.BootstrapOwner(ctx, "owner", "pw-2"))(t)
	if me := must(c.Me(ctx))(t); me.User.Kind != "apiToken" || len(me.Permissions) != 1 {
		t.Errorf("Me = %+v", me)
	}
	exp := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	tok := must(c.CreateAPIToken(ctx, APITokenCreate{Name: "ci", Scope: []string{"videos.read"}, ExpiresAt: exp}))(t)
	if tok.Secret != "cove_secret_1" || tok.ID == "" {
		t.Errorf("CreateAPIToken = %+v", tok)
	}
	_, _ = c.CreateAPIToken(ctx, APITokenCreate{Name: "all"})
	noErr(t, c.RevokeAPIToken(ctx, tok.ID))
	noErr(t, c.Health(ctx))
	wantReq(t, *got, 0, "POST", "/api/auth/login", `{"password":"pw-1","username":"u"}`)
	wantReq(t, *got, 1, "POST", "/api/auth/refresh", `{"refreshToken":"ref-1"}`)
	wantReq(t, *got, 2, "POST", "/api/auth/logout", `{"refreshToken":"ref-1"}`)
	wantReq(t, *got, 3, "GET", "/api/auth/bootstrap-status", "")
	wantReq(t, *got, 4, "POST", "/api/auth/bootstrap-owner", `{"password":"pw-2","username":"owner"}`)
	wantReq(t, *got, 5, "GET", "/api/auth/me", "")
	wantReq(t, *got, 6, "POST", "/api/apitokens", `{"expiresAt":"2027-01-02T03:04:05Z","name":"ci","scope":["videos.read"]}`)
	wantReq(t, *got, 7, "POST", "/api/apitokens", `{"name":"all"}`)
	wantReq(t, *got, 8, "DELETE", "/api/apitokens/6f1c2a9e-3b4d-4e5f-8a7b-0c1d2e3f4a5b", "")
	wantReq(t, *got, 9, "GET", "/health", "")
	if _, err := c.RefreshSession(ctx, ""); err == nil {
		t.Error("an empty refresh token accepted")
	}

	// Secrets the client has seen never reach an error.
	leak := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad acc-1 ref-1 cove_secret_1 pw-1 pw-2"}`))
	})
	c.seen.Range(func(k, v any) bool { leak.seen.Store(k, v); return true })
	_, err := leak.Me(ctx)
	for _, secret := range []string{"acc-1", "ref-1", "cove_secret_1", "pw-1", "pw-2"} {
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("error %v shows %s", err, secret)
		}
	}

	l, gotL := replier(t, 200, `[]`)
	_, _ = l.APITokens(ctx)
	_, _ = l.Logs(ctx, LogInfo, 50)
	_, _ = l.Logs(ctx, "", 0)
	wantReq(t, *gotL, 0, "GET", "/api/apitokens", "")
	wantReq(t, *gotL, 1, "GET", "/api/logs?level=Information&limit=50", "")
	wantReq(t, *gotL, 2, "GET", "/api/logs", "")

	if second(l.Logs(ctx, "Information", 0)) == nil || len(*gotL) != 3 {
		t.Error("an unknown severity was sent")
	}
	lines, _ := replier(t, 200, `[{"level":"Fatal"},{"level":"Verbose"},{"level":"Error"}]`)
	if es := must(lines.Logs(ctx, "", 0))(t); es[0].Level != LogCritical || es[1].Level != LogTrace || es[2].Level != LogError {
		t.Errorf("Logs = %+v", es)
	}

	sr, gotS := replier(t, 200, `{"groups":[{"type":"video","items":[{"id":1,"title":"a"}]}],"failedTypes":[]}`)
	if r := must(sr.Search(ctx, "ab c", 5))(t); len(r.Groups) != 1 || r.Groups[0].Items[0].ID != 1 {
		t.Errorf("Search = %+v", r)
	}
	_, _ = sr.Search(ctx, "ab", 0)
	wantReq(t, *gotS, 0, "GET", "/api/search/global?perType=5&q=ab+c", "")
	wantReq(t, *gotS, 1, "GET", "/api/search/global?q=ab", "")
}
