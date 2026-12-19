package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("other"), false},
		{context.Canceled, false},
		{fmt.Errorf("cove: get: %w", context.DeadlineExceeded), true},
		{&HTTPError{StatusCode: 429}, true},
		{fmt.Errorf("wrapped: %w", &HTTPError{StatusCode: 503}), true},
		{&HTTPError{StatusCode: 502}, true},
		{&HTTPError{StatusCode: 504}, true},
		{&HTTPError{StatusCode: 500}, false},
		{&HTTPError{StatusCode: 404}, false},
		{&HTTPError{StatusCode: 409}, false},
		{timeoutErr{}, true},
		{&redactedError{msg: "scrubbed", err: timeoutErr{}}, true},
	}
	for _, tc := range cases {
		if got := IsRetryable(tc.err); got != tc.want {
			t.Errorf("IsRetryable(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestScrubbedErrorKeepsItsCause(t *testing.T) {
	c := NewClient("http://cove.test", WithAPIToken("tok-secret"))
	err := c.redactErr(fmt.Errorf("dial tok-secret: %w", timeoutErr{}))
	if err.Error() != "dial [REDACTED]: i/o timeout" {
		t.Errorf("text = %q", err)
	}
	var te timeoutErr
	if !errors.As(err, &te) || !IsRetryable(err) {
		t.Errorf("cause lost: %#v", err)
	}
}

func TestClientTimeoutIsRetryable(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	c := serve(t, func(w http.ResponseWriter, r *http.Request) { <-block })
	c.http = &http.Client{Timeout: 50 * time.Millisecond}
	_, err := c.GetVideo(context.Background(), 1)
	if !IsRetryable(err) {
		t.Errorf("client timeout %v: not retryable", err)
	}
}
