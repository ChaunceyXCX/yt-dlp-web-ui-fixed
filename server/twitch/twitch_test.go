package twitch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHasCredentials(t *testing.T) {
	if NewAuthenticationManager("", "").HasCredentials() {
		t.Fatal("empty credentials must not be reported as configured")
	}

	if !NewAuthenticationManager("id", "secret").HasCredentials() {
		t.Fatal("expected credentials to be detected")
	}
}

func TestGetAccessTokenSurfacesUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"status":400,"message":"invalid client"}`))
	}))
	defer srv.Close()

	am := NewAuthenticationManager("id", "wrong")
	am.tokenURL = srv.URL

	_, err := am.GetAccessToken()
	if err == nil {
		t.Fatal("expected an error")
	}

	// the upstream message is the only actionable information: without it the
	// operator only sees "status non OK: 400 Bad Request" in the logs
	if !strings.Contains(err.Error(), "invalid client") {
		t.Fatalf("error should contain the upstream message, got: %v", err)
	}

	if !strings.Contains(err.Error(), "400") {
		t.Fatalf("error should contain the status code, got: %v", err)
	}

	if am.LastError() == nil {
		t.Fatal("last error should be recorded")
	}
}

func TestGetAccessTokenIsCached(t *testing.T) {
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		json.NewEncoder(w).Encode(AuthResponse{
			AccessToken: "token",
			ExpiresIn:   3600,
		})
	}))
	defer srv.Close()

	am := NewAuthenticationManager("id", "secret")
	am.tokenURL = srv.URL

	first, err := am.GetAccessToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	second, err := am.GetAccessToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if first.Token != second.Token {
		t.Fatal("expected the same cached token")
	}

	if calls.Load() != 1 {
		t.Fatalf("token endpoint called %d times, want 1", calls.Load())
	}
}

func TestGetAccessTokenRenewsExpiredToken(t *testing.T) {
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		json.NewEncoder(w).Encode(AuthResponse{AccessToken: "token", ExpiresIn: 1})
	}))
	defer srv.Close()

	am := NewAuthenticationManager("id", "secret")
	am.tokenURL = srv.URL

	if _, err := am.GetAccessToken(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// force the expiry instead of sleeping
	am.mu.Lock()
	am.accesToken.Expiry = time.Now().Add(-time.Minute)
	am.mu.Unlock()

	if _, err := am.GetAccessToken(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls.Load() != 2 {
		t.Fatalf("token endpoint called %d times, want 2", calls.Load())
	}
}

func TestPollStreamSurfacesApiError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"Unauthorized","status":401,"message":"Invalid OAuth token"}`))
	}))
	defer srv.Close()

	am := NewAuthenticationManager("id", "secret")
	am.accesToken = &AccessToken{Token: "t", Expiry: time.Now().Add(time.Hour)}

	c := NewTwitchClient(am)
	c.apiURL = srv.URL

	err := c.PollStream("someone", make(chan *StreamInfo, 1))
	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), "Invalid OAuth token") {
		t.Fatalf("error should surface the api message, got: %v", err)
	}
}

func TestPollStreamOffline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
	}))
	defer srv.Close()

	am := NewAuthenticationManager("id", "secret")
	am.accesToken = &AccessToken{Token: "t", Expiry: time.Now().Add(time.Hour)}

	c := NewTwitchClient(am)
	c.apiURL = srv.URL

	live := make(chan *StreamInfo, 1)
	if err := c.PollStream("someone", live); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stream := <-live
	if stream.IsLive {
		t.Fatal("expected the channel to be reported offline")
	}
}

func TestRecordPollBacksOff(t *testing.T) {
	m := &Monitor{
		failures: make(map[string]*pollFailure),
		interval: 5 * time.Minute,
	}

	now := time.Now()
	failure := errorString("status 400")

	m.recordPoll("someone", failure, now)

	if got := m.failures["someone"]; got == nil || got.attempts != 1 {
		t.Fatalf("expected 1 attempt, got %+v", m.failures["someone"])
	}

	if !m.inCooldown("someone", now.Add(time.Minute)) {
		t.Fatal("expected the channel to be in cooldown")
	}

	for i := 0; i < 10; i++ {
		m.recordPoll("someone", failure, now)
	}

	// the backoff is capped so that a recovered channel is retried within an hour
	wait := m.failures["someone"].nextAttempt.Sub(now)
	if wait > maxPollBackoff {
		t.Fatalf("backoff %s exceeds the cap %s", wait, maxPollBackoff)
	}

	m.recordPoll("someone", nil, now)

	if _, ok := m.failures["someone"]; ok {
		t.Fatal("a successful poll must reset the failure state")
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }
