package cove

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fakeJWT(exp time.Time, n int) string {
	p := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"iat":%d,"exp":%d,"n":%d}`, time.Now().Unix(), exp.Unix(), n)))
	return "hdr." + p + ".sig"
}

// loginServer issues a new session token per login, valid for life.
func loginServer(t *testing.T, life time.Duration, logins *atomic.Int32, seen *sync.Map) *Client {
	t.Helper()
	var mu sync.Mutex
	current := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"password":"pw-secret"`) {
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED","message":"bad login pw-secret"}`))
				return
			}
			mu.Lock()
			current = fakeJWT(time.Now().Add(life), int(logins.Add(1)))
			tok := current
			mu.Unlock()
			_, _ = w.Write([]byte(`{"token":"` + tok + `"}`))
			return
		}
		mu.Lock()
		ok := r.Header.Get("Authorization") == "Bearer "+current
		mu.Unlock()
		if !ok {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED","message":"expired"}`))
			return
		}
		seen.Store(r.Header.Get("Authorization"), true)
		_, _ = w.Write([]byte(`{"id":1}`))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, WithLogin("u", "pw-secret"))
}

func TestLoginIsLazyAndReused(t *testing.T) {
	var logins atomic.Int32
	var seen sync.Map
	c := loginServer(t, 15*time.Minute, &logins, &seen)
	if logins.Load() != 0 {
		t.Fatal("logged in before the first request")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.GetVideo(context.Background(), 1); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if logins.Load() != 1 {
		t.Errorf("%d logins for 8 concurrent requests, want 1", logins.Load())
	}
}

// The lifetime counts, not the clock: neither short tokens nor a server whose
// clock is behind make every request log in.
func TestLoginRenewsBeforeExpiry(t *testing.T) {
	for name, tok := range map[string]string{
		"short":        fakeJWT(time.Now().Add(40*time.Second), 1),
		"server clock": "h." + base64.RawURLEncoding.EncodeToString([]byte(`{"iat":1000,"exp":1900}`)) + ".s",
	} {
		var logins, renewals int
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			switch r.URL.Path {
			case "/api/auth/login":
				logins++
			case "/api/auth/refresh":
				renewals++
				if want := fmt.Sprintf(`{"refreshToken":"ref-%d"}`, renewals); string(b) != want {
					t.Errorf("renewal sent %s, want %s", b, want)
				}
			}
			_, _ = fmt.Fprintf(w, `{"id":1,"token":%q,"refreshToken":"ref-%d"}`, tok, renewals+1)
		})
		c = NewClient(c.baseURL, WithLogin("u", "pw-secret"))
		for range 3 {
			_ = must(c.GetVideo(context.Background(), 1))(t)
		}
		if logins != 1 || renewals != 0 {
			t.Errorf("%s: %d logins and %d renewals for 3 requests", name, logins, renewals)
		}
		for range 2 {
			c.renewAt = time.Now()
			_ = must(c.GetVideo(context.Background(), 1))(t)
		}
		if logins != 1 || renewals != 2 {
			t.Errorf("%s: %d logins and %d renewals at the end of the token", name, logins, renewals)
		}
	}
}

// A refused login is not repeated: Cove would lock the account.
func TestRefusedLoginIsNotRepeated(t *testing.T) {
	ctx := context.Background()
	var logins, anon int
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			logins++
			w.WriteHeader(401)
			return
		}
		anon++
		_, _ = w.Write([]byte(`{}`))
	})
	c := NewClient(srv.baseURL, WithLogin("u", "pw-wrong"))
	for range 5 {
		var he *HTTPError
		if _, err := c.GetVideo(ctx, 1); !errors.As(err, &he) || he.StatusCode != 401 {
			t.Errorf("err = %v", err)
		}
	}
	noErr(t, c.Health(ctx))
	_ = must(c.BootstrapStatus(ctx))(t)
	if logins != 1 || anon != 2 {
		t.Errorf("%d logins, %d requests that need none", logins, anon)
	}
	c.refusedTill = time.Now()
	_, _ = c.GetVideo(ctx, 1)
	if logins != 2 {
		t.Errorf("%d logins after the wait", logins)
	}
}

// Another request's login must not hold one past its own deadline.
func TestLoginWaitHonoursContext(t *testing.T) {
	started := make(chan struct{})
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		w.WriteHeader(http.StatusTooManyRequests)
	})
	c := NewClient(srv.baseURL, WithLogin("u", "pw"))
	first, stop := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { _, err := c.GetVideo(first, 1); done <- err }()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	begin := time.Now()
	if _, err := c.GetVideo(ctx, 1); !errors.Is(err, context.DeadlineExceeded) || time.Since(begin) > time.Second {
		t.Errorf("second request: %v after %v", err, time.Since(begin))
	}
	stop()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("first request: %v", err)
	}
}

// Go repeats a redirected write as a GET, which "succeeds", or sends its body
// to the other host.
func TestRedirectedWritesFail(t *testing.T) {
	ctx := context.Background()
	other := serve(t, func(http.ResponseWriter, *http.Request) { t.Error("followed to the other host") })
	elsewhere := strings.Replace(other.baseURL, "127.0.0.1", "localhost", 1)
	for _, code := range []int{301, 302, 307, 308} {
		var n int
		srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
			n++
			to := elsewhere
			if code < 307 {
				to = "/moved"
			}
			http.Redirect(w, r, to+r.URL.Path, code)
		})
		for _, c := range []*Client{srv, NewClient(srv.baseURL, WithHTTPClient(&http.Client{}))} {
			var he *HTTPError
			_, err := c.CreateUser(ctx, UserCreate{Username: "ann", Password: "hunter22hunter"})
			if !errors.As(err, &he) || he.StatusCode != code || !strings.Contains(err.Error(), "redirected to ") {
				t.Errorf("%d: %v", code, err)
			}
		}
		if n != 2 {
			t.Errorf("%d: %d requests, want 2", code, n)
		}
	}
	var got []string
	read := serve(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Path)
		if !strings.HasPrefix(r.URL.Path, "/moved") {
			http.Redirect(w, r, "/moved"+r.URL.Path, http.StatusMovedPermanently)
			return
		}
		_, _ = w.Write([]byte(`{"id":1}`))
	})
	if v, err := read.GetVideo(ctx, 1); err != nil || v.ID != 1 || len(got) != 2 {
		t.Errorf("a redirected read = %v, %v after %v", v, err, got)
	}
}

func TestRedirectsStayOnTheServer(t *testing.T) {
	other := serve(t, func(http.ResponseWriter, *http.Request) { t.Error("the token went to another port") })
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.baseURL+r.URL.Path, http.StatusFound)
	})
	var he *HTTPError
	if _, err := c.GetVideo(context.Background(), 1); !errors.As(err, &he) || he.StatusCode != 302 {
		t.Errorf("a read redirected to another port = %v", err)
	}
	for _, tc := range []struct {
		from, to string
		ok       bool
	}{
		{"http://cove.test:5073/a", "http://cove.test:5073/b", true},
		{"http://cove.test/a", "http://cove.test:80/b", true},
		{"http://cove.test/a", "https://COVE.test/a", true},
		{"https://cove.test/a", "http://cove.test/a", false},
		{"http://cove.test:5073/a", "https://cove.test/a", false},
		{"https://cove.test/a", "https://cove.test:8443/a", false},
		{"http://cove.test/a", "http://other.test/a", false},
	} {
		if got := sameServer(must(url.Parse(tc.from))(t), must(url.Parse(tc.to))(t)); got != tc.ok {
			t.Errorf("%s to %s = %v", tc.from, tc.to, got)
		}
	}
}

func TestLoginRetriesOnceOn401(t *testing.T) {
	var logins atomic.Int32
	var seen sync.Map
	c := loginServer(t, 15*time.Minute, &logins, &seen)
	if _, err := c.GetVideo(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	// Cove forgets the session (restart): the next request re-logs in.
	c.jwt = fakeJWT(time.Now().Add(time.Hour), 99)
	if _, err := c.GetVideo(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if logins.Load() != 2 {
		t.Errorf("%d logins, want 2", logins.Load())
	}
}

func TestLoginRetryResendsBody(t *testing.T) {
	var bodies []string
	first := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			_, _ = w.Write([]byte(`{"token":"opaque"}`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if first {
			first = false
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, WithLogin("u", "p"))
	if err := c.SetEntityImage(context.Background(), KindVideo, 1, strings.NewReader("IMG"), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] || !strings.Contains(bodies[0], "IMG") {
		t.Errorf("bodies = %q", bodies)
	}
}

func TestLoginFailureScrubsCredentials(t *testing.T) {
	var logins atomic.Int32
	var seen sync.Map
	c := loginServer(t, time.Hour, &logins, &seen)
	c.remember("pw-secret")
	bad := NewClient(c.baseURL, WithLogin("u", "pw-secret-wrong"))
	_, err := bad.GetVideo(context.Background(), 1)
	if err == nil {
		t.Fatal("bad login accepted")
	}
	var he *HTTPError
	if !errors.As(err, &he) || he.StatusCode != 401 {
		t.Errorf("err = %v", err)
	}
	// An echoed password and the live session token must both be scrubbed.
	if _, err := c.GetVideo(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	c.remember("pw-secret")
	e := &HTTPError{Body: c.redact("x pw-secret y " + c.jwt)}
	if strings.Contains(e.Body, "pw-secret") || strings.Contains(e.Body, c.jwt) {
		t.Errorf("redact left a secret: %q", e.Body)
	}
}

func TestLoginWaitsOutARateLimit(t *testing.T) {
	saved := loginWaits
	loginWaits = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { loginWaits = saved }()
	var logins int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			logins++
			if logins < 3 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write([]byte(`{"token":"t"}`))
			return
		}
		_, _ = w.Write([]byte(`{"version":"1.9.0"}`))
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL, WithLogin("u", "p")).GetVideo(context.Background(), 1); err != nil || logins != 3 {
		t.Fatalf("err %v after %d logins", err, logins)
	}
	logins = -10
	if _, err := NewClient(srv.URL, WithLogin("u", "p")).GetVideo(context.Background(), 1); err == nil {
		t.Error("a login refused past every wait succeeded")
	}
}
