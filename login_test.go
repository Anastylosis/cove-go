package cove

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fakeJWT(exp time.Time, n int) string {
	p := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d,"n":%d}`, exp.Unix(), n)))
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

func TestLoginRefreshesBeforeExpiry(t *testing.T) {
	var logins atomic.Int32
	var seen sync.Map
	c := loginServer(t, 30*time.Second, &logins, &seen) // inside the renewal margin
	for range 3 {
		if _, err := c.GetVideo(context.Background(), 1); err != nil {
			t.Fatal(err)
		}
	}
	if logins.Load() != 3 {
		t.Errorf("%d logins, want a fresh one per request while the token is about to expire", logins.Load())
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
	c.mu.Lock()
	c.jwt = fakeJWT(time.Now().Add(time.Hour), 99)
	c.jwtExp = time.Now().Add(time.Hour)
	c.mu.Unlock()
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
	if _, err := NewClient(srv.URL, WithLogin("u", "p")).Status(context.Background()); err != nil || logins != 3 {
		t.Fatalf("err %v after %d logins", err, logins)
	}
	logins = -10
	if _, err := NewClient(srv.URL, WithLogin("u", "p")).Status(context.Background()); err == nil {
		t.Error("a login refused past every wait succeeded")
	}
}
