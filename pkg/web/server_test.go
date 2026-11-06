package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRateLimiter_TokenBucket(t *testing.T) {
	// Rate limiter with 5 tokens capacity, 2 tokens/sec refill
	lim := NewIPRateLimiter(2.0, 5.0)

	testIP := "192.168.1.100"

	// First 5 requests should pass
	for i := 0; i < 5; i++ {
		if !lim.Allow(testIP) {
			t.Fatalf("request %d should have been allowed within burst capacity", i+1)
		}
	}

	// 6th request immediately after should be blocked (capacity exhausted)
	if lim.Allow(testIP) {
		t.Fatalf("request 6 should have been rejected (bucket depleted)")
	}

	// Sleep 600ms (refills ~1.2 tokens)
	time.Sleep(600 * time.Millisecond)

	// Next request should pass
	if !lim.Allow(testIP) {
		t.Fatalf("request after refill should have been allowed")
	}

	// Distinct IP should have its own full bucket
	otherIP := "10.0.0.1"
	if !lim.Allow(otherIP) {
		t.Fatalf("distinct IP should have had an independent fresh bucket")
	}
}

func TestRateLimitMiddleware_HTTP429(t *testing.T) {
	lim := NewIPRateLimiter(1.0, 2.0)
	handler := RateLimitMiddleware(lim, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	}))

	req1 := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req1.RemoteAddr = "192.0.2.1:12345"
	rr1 := httptest.NewRecorder()
	handler.ServeHTTP(rr1, req1)
	if rr1.Code != http.StatusOK {
		t.Fatalf("request 1 expected 200, got %d", rr1.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req2.RemoteAddr = "192.0.2.1:12345"
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("request 2 expected 200, got %d", rr2.Code)
	}

	// 3rd request should hit HTTP 429
	req3 := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req3.RemoteAddr = "192.0.2.1:12345"
	rr3 := httptest.NewRecorder()
	handler.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusTooManyRequests {
		t.Fatalf("request 3 expected 429 Too Many Requests, got %d", rr3.Code)
	}
	if !strings.Contains(rr3.Body.String(), "rate limit exceeded") {
		t.Fatalf("expected rate limit error message in body, got: %s", rr3.Body.String())
	}
}

func TestCORSMiddleware(t *testing.T) {
	handler := corsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("payload"))
	}))

	// Test OPTIONS preflight
	req := httptest.NewRequest(http.MethodOptions, "/api/status", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("OPTIONS preflight expected 200 OK, got %d", rr.Code)
	}
	if rr.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected Access-Control-Allow-Origin: *")
	}
	if !strings.Contains(rr.Header().Get("Access-Control-Allow-Methods"), "GET") {
		t.Fatalf("expected GET in allowed methods")
	}

	// Test standard GET
	reqGet := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rrGet := httptest.NewRecorder()
	handler.ServeHTTP(rrGet, reqGet)

	if rrGet.Code != http.StatusOK {
		t.Fatalf("GET expected 200 OK, got %d", rrGet.Code)
	}
	if rrGet.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected Access-Control-Allow-Origin: * on GET")
	}
}
