package decisions

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientJudgeRequestShapeAndHeaders(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/v1/systemone" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content-type = %q", r.Header.Get("Content-Type"))
		}
		if strings.Contains(r.URL.String(), "test-secret") || strings.Contains(r.URL.String(), "%E7") {
			t.Errorf("credentials or text leaked into URL: %s", r.URL)
		}
		body, _ := io.ReadAll(r.Body)
		var got RequestRouteRequest
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("request body: %v", err)
		}
		if got.State.UserMessage != "继续昨天那个任务\n原文" || !got.State.HasActiveTask || got.Model != "jev-1.16.0" {
			t.Errorf("request = %+v", got)
		}
		if len(got.Questions) != 1 || got.Questions["request_route"].Type != "choice" {
			t.Errorf("questions = %+v", got.Questions)
		}
		var raw map[string]any
		_ = json.Unmarshal(body, &raw)
		if len(raw) != 3 {
			t.Errorf("unexpected top-level request fields: %v", raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"jev-1.16.0","answers":{}}`))
	}))
	defer srv.Close()

	c := NewClient()
	c.Endpoint = srv.URL + "/v1/systemone"
	raw, err := c.Judge(context.Background(), "test-secret", NewRequestRouteRequest("继续昨天那个任务\n原文", true, "jev-1.16.0"))
	if err != nil {
		t.Fatalf("Judge: %v", err)
	}
	if !strings.Contains(string(raw), `"jev-1.16.0"`) {
		t.Fatalf("raw response = %s", raw)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want exactly 1 (no retry)", calls.Load())
	}
}

func TestClientJudgeOmitsAuthorizationWhenKeyEmpty(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if values := r.Header.Values("Authorization"); len(values) != 0 {
			t.Errorf("Authorization = %v, want omitted", values)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content-type = %q", r.Header.Get("Content-Type"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"jev-1.14.0","answers":{}}`))
	}))
	defer srv.Close()

	c := NewClientForBaseURL(srv.URL)
	raw, err := c.Judge(context.Background(), "", NewRequestRouteRequest("hi", false, "typesafe/jev-latest"))
	if err != nil {
		t.Fatalf("Judge: %v", err)
	}
	if !strings.Contains(string(raw), `"jev-1.14.0"`) {
		t.Fatalf("raw response = %s", raw)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestClientJudgeHTTPErrorsNoRetry(t *testing.T) {
	for _, status := range []int{401, 429, 500, 302} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(status)
			_, _ = w.Write([]byte("provider body with secret text . should not leak"))
		}))
		c := NewClient()
		c.Endpoint = srv.URL
		_, err := c.Judge(context.Background(), "test-secret", NewRequestRouteRequest("hi", false, "jev-1.16.0"))
		srv.Close()
		if err == nil || CallErrorReason(err) != ReasonHTTPError {
			t.Fatalf("status %d: err=%v reason=%v", status, err, CallErrorReason(err))
		}
		if strings.Contains(err.Error(), "secret") {
			t.Fatalf("error leaked response body: %q", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("status %d calls=%d, want 1", status, calls.Load())
		}
	}
}

func TestClientJudgeTimeout(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		started <- struct{}{}
		<-release
	}))
	defer func() { close(release); srv.Close() }()
	c := NewClient()
	c.Endpoint = srv.URL
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.Judge(ctx, "test-secret", NewRequestRouteRequest("hi", false, "jev-1.16.0"))
	if err == nil || CallErrorReason(err) != ReasonTimeout {
		t.Fatalf("err=%v reason=%v", err, CallErrorReason(err))
	}
	select {
	case <-started:
	default:
		t.Fatal("server never saw the request")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestClientJudgeNetworkError(t *testing.T) {
	c := &Client{HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("boom")
	})}}
	_, err := c.Judge(context.Background(), "test-secret", NewRequestRouteRequest("hi", false, "jev-1.16.0"))
	if err == nil || CallErrorReason(err) != ReasonNetworkError {
		t.Fatalf("err=%v reason=%v", err, CallErrorReason(err))
	}
	if strings.Contains(err.Error(), "test-secret") {
		t.Fatal("credential leaked in error")
	}
	if got := CallErrorReason(errors.New("unknown")); got != ReasonNetworkError {
		t.Fatalf("unknown reason = %q", got)
	}
}

func TestClientJudgeResponseTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(strings.Repeat("x", MaxResponseBytes+1)))
	}))
	defer srv.Close()
	c := NewClient()
	c.Endpoint = srv.URL
	_, err := c.Judge(context.Background(), "test-secret", NewRequestRouteRequest("hi", false, "jev-1.16.0"))
	if err == nil || CallErrorReason(err) != ReasonResponseTooLarge {
		t.Fatalf("err=%v reason=%v", err, CallErrorReason(err))
	}
}

func TestClientJudgeResponseAtLimitAccepted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(strings.Repeat("x", MaxResponseBytes)))
	}))
	defer srv.Close()
	c := NewClient()
	c.Endpoint = srv.URL
	raw, err := c.Judge(context.Background(), "test-secret", NewRequestRouteRequest("hi", false, "jev-1.16.0"))
	if err != nil || len(raw) != MaxResponseBytes {
		t.Fatalf("err=%v len=%d", err, len(raw))
	}
}

func TestClientDoesNotFollowRedirect(t *testing.T) {
	var following atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/next" {
			following.Add(1)
			w.WriteHeader(200)
			return
		}
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	defer srv.Close()
	c := NewClient()
	c.Endpoint = srv.URL
	_, err := c.Judge(context.Background(), "test-secret", NewRequestRouteRequest("hi", false, "jev-1.16.0"))
	if err == nil || CallErrorReason(err) != ReasonHTTPError {
		t.Fatalf("err=%v reason=%v", err, CallErrorReason(err))
	}
	if following.Load() != 0 {
		t.Fatal("redirect was followed")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEndpointForBaseURL(t *testing.T) {
	tests := []struct {
		name string
		base string
		want string
	}{
		{"empty uses official", "", DefaultEndpoint},
		{"official origin", DefaultBaseURL, DefaultEndpoint},
		{"trailing slash", "https://gateway.example.com/", "https://gateway.example.com/v1/systemone"},
		{"path prefix", "https://gateway.example.com/company/proxy/", "https://gateway.example.com/company/proxy/v1/systemone"},
		{"versioned base", "https://gateway.example.com/company/v1/", "https://gateway.example.com/company/v1/systemone"},
		{"full endpoint", "https://gateway.example.com/company/v1/systemone/", "https://gateway.example.com/company/v1/systemone"},
		{"self hosted http", "http://127.0.0.1:8080", "http://127.0.0.1:8080/v1/systemone"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := EndpointForBaseURL(tc.base); got != tc.want {
				t.Fatalf("EndpointForBaseURL(%q) = %q, want %q", tc.base, got, tc.want)
			}
		})
	}
}

func TestNewClientForBaseURLPreservesNoRedirectPolicy(t *testing.T) {
	c := NewClientForBaseURL("https://gateway.example.com/proxy/")
	if c.Endpoint != "https://gateway.example.com/proxy/v1/systemone" {
		t.Fatalf("Endpoint = %q", c.Endpoint)
	}
	if c.HTTPClient == nil || c.HTTPClient.CheckRedirect == nil {
		t.Fatal("client must keep redirect policy")
	}
	if err := c.HTTPClient.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect = %v, want http.ErrUseLastResponse", err)
	}
}
