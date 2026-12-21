package cove

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBearerAndErrorParsing(t *testing.T) {
	const tok = "secret-token-123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+tok {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED","message":"bad token ` + tok + `"}`))
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL+"/", WithAPIToken(tok)).GetVideo(context.Background(), 1)
	var he *HTTPError
	if !errors.As(err, &he) {
		t.Fatalf("err = %v, want *HTTPError", err)
	}
	if he.Code != "UNAUTHORIZED" || he.StatusCode != 401 {
		t.Errorf("got %+v", he)
	}
	if strings.Contains(err.Error(), tok) || strings.Contains(he.Body, tok) {
		t.Errorf("token leaked: %q", err)
	}
}

func TestNotFoundProblem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"title":"Not Found","status":404}`))
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL).GetVideo(context.Background(), 9)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestFindVideosPages(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			var b strings.Builder
			b.WriteString(`{"totalCount":101,"items":[`)
			for i := range 100 {
				if i > 0 {
					b.WriteString(",")
				}
				b.WriteString(`{"id":1}`)
			}
			b.WriteString(`]}`)
			_, _ = w.Write([]byte(b.String()))
			return
		}
		_, _ = w.Write([]byte(`{"totalCount":101,"items":[{"id":2}]}`))
	}))
	defer srv.Close()

	vs, err := NewClient(srv.URL).FindVideosByFingerprint(context.Background(), "oshash", "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 101 || calls != 2 {
		t.Errorf("got %d videos in %d calls", len(vs), calls)
	}
}

func TestShortSecretsDoNotGarbleErrors(t *testing.T) {
	c, _ := replier(t, 400, `{"message":"a bad password"}`)
	c.remember("a", "password")
	if err := c.Health(context.Background()); err == nil || err.Error() != "cove: 400 Bad Request: a bad [REDACTED]" {
		t.Errorf("error = %v", err)
	}
}

func TestHTTPErrorShapes(t *testing.T) {
	for body, want := range map[string]string{
		`{"code":"X","message":"m"}`:                        "m",
		`{"error":"e"}`:                                     "e",
		`{"title":"Bad Request","status":400,"detail":"d"}`: "d",
		`{"title":"T","status":400}`:                        "T",
		`{"title":"T","errors":{"b":["x"],"a":["y","z"]},"error":{"nested":1}}`: "a: y; a: z; b: x",
		`plain`: "plain",
	} {
		c, _ := replier(t, 400, body)
		err := c.Health(context.Background())
		if err == nil || err.Error() != "cove: 400 Bad Request: "+want {
			t.Errorf("%s = %v, want %q", body, err, want)
		}
	}
}

// Cove may quote a secret back escaped, by its own JSON rules.
func TestEscapedSecretsAreScrubbed(t *testing.T) {
	const secret = `p&ss"w<rd+é\1`
	for _, body := range []string{secret, `p\u0026ss\"w\u003crd+é\\1`, `p\u0026ss\u0022w\u003Crd\u002B\u00E9\\1`} {
		c, _ := replier(t, 400, "x "+body+" y")
		c.remember(secret)
		if err := c.Health(context.Background()); err == nil || err.Error() != "cove: 400 Bad Request: x [REDACTED] y" {
			t.Errorf("%s = %v", body, err)
		}
	}
	long, _ := replier(t, 400, strings.Repeat("a", maxErrorBody-8)+"super-secret-value")
	long.remember("super-secret-value")
	if err := long.Health(context.Background()); strings.Contains(err.Error(), "super") {
		t.Error("a secret at the cut leaks its head")
	}
}
