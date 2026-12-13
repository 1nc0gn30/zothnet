package web

import (
	"encoding/json"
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

	newReq := func(method, origin string) *http.Request {
		req := httptest.NewRequest(method, "/api/status", nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		return req
	}

	// Loopback origin is reflected with Vary.
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, newReq(http.MethodGet, "http://127.0.0.1:3000"))
	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:3000" {
		t.Fatalf("loopback Origin must be reflected, got %q", got)
	}
	if rr.Header().Get("Vary") != "Origin" {
		t.Fatalf("reflected CORS must carry Vary: Origin")
	}

	// Evil origins are never echoed.
	for _, evil := range []string{"https://evil.example", "http://127.0.0.1.evil.com", "http://localhost.evil.com"} {
		rrEvil := httptest.NewRecorder()
		handler.ServeHTTP(rrEvil, newReq(http.MethodGet, evil))
		if got := rrEvil.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("evil Origin %q must not be echoed, got %q", evil, got)
		}
	}

	// No Origin header: no echo, request still served.
	rrPlain := httptest.NewRecorder()
	handler.ServeHTTP(rrPlain, newReq(http.MethodGet, ""))
	if rrPlain.Code != http.StatusOK {
		t.Fatalf("GET without Origin expected 200 OK, got %d", rrPlain.Code)
	}
	if got := rrPlain.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("absent Origin must not be echoed, got %q", got)
	}

	// OPTIONS preflight still answers 200.
	rrOpt := httptest.NewRecorder()
	handler.ServeHTTP(rrOpt, newReq(http.MethodOptions, "http://localhost:3000"))
	if rrOpt.Code != http.StatusOK {
		t.Fatalf("OPTIONS preflight expected 200 OK, got %d", rrOpt.Code)
	}
}

func TestIsLoopbackOrigin(t *testing.T) {
	for _, ok := range []string{
		"http://127.0.0.1", "http://127.0.0.1:3000", "http://localhost:8080",
		"http://[::1]:5173", "http://localhost/x",
	} {
		if !isLoopbackOrigin(ok) {
			t.Errorf("expected loopback Origin %q to be trusted", ok)
		}
	}
	for _, bad := range []string{
		"", "null", "https://evil.example", "http://127.0.0.1.evil.com",
		"http://localhost.evil.com", "http://169.254.169.254", "file://etc",
	} {
		if isLoopbackOrigin(bad) {
			t.Errorf("expected Origin %q to be rejected", bad)
		}
	}
}

func TestOriginGateMiddleware(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := originGateMiddleware(inner)

	// Cross-origin POST is refused before reaching the handler.
	req := httptest.NewRequest(http.MethodPost, "/api/ledger/send", strings.NewReader(`{}`))
	req.Header.Set("Origin", "https://evil.example")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("evil-origin POST expected 403, got %d", rr.Code)
	}

	// Cross-origin GET passes through (browser enforces the missing echo).
	reqGet := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	reqGet.Header.Set("Origin", "https://evil.example")
	rrGet := httptest.NewRecorder()
	handler.ServeHTTP(rrGet, reqGet)
	if rrGet.Code != http.StatusOK {
		t.Fatalf("evil-origin GET expected passthrough 200, got %d", rrGet.Code)
	}

	// Loopback POST passes through.
	reqOk := httptest.NewRequest(http.MethodPost, "/api/ledger/send", strings.NewReader(`{}`))
	reqOk.Header.Set("Origin", "http://127.0.0.1:3000")
	rrOk := httptest.NewRecorder()
	handler.ServeHTTP(rrOk, reqOk)
	if rrOk.Code != http.StatusOK {
		t.Fatalf("loopback POST expected passthrough 200, got %d", rrOk.Code)
	}
}

func TestDecodeJSONBodyCapsAndRejects(t *testing.T) {
	newReq := func(body string) (*httptest.ResponseRecorder, *http.Request, bool) {
		req := httptest.NewRequest(http.MethodPost, "/api/x", strings.NewReader(body))
		rr := httptest.NewRecorder()
		var dst map[string]interface{}
		ok := decodeJSONBody(rr, req, &dst, maxJSONBodyBytes)
		return rr, req, ok
	}

	rr, _, ok := newReq(`{"a":1}`)
	if !ok || rr.Code != http.StatusOK {
		t.Fatalf("valid JSON must decode")
	}

	rrBad, _, okBad := newReq(`{nope`)
	if okBad || rrBad.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON must 400, got ok=%v code=%d", okBad, rrBad.Code)
	}

	big := httptest.NewRequest(http.MethodPost, "/api/x", strings.NewReader(strings.Repeat("y", maxJSONBodyBytes+8)))
	rrBig := httptest.NewRecorder()
	var dstBig map[string]interface{}
	if decodeJSONBody(rrBig, big, &dstBig, maxJSONBodyBytes) {
		t.Fatalf("oversize body must be rejected")
	}
	if rrBig.Code != http.StatusBadRequest {
		t.Fatalf("oversize body expected 400, got %d", rrBig.Code)
	}
}

func TestSecurityHeadersMiddleware(t *testing.T) {
	handler := securityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if got := rr.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff, got %q", got)
	}
	if csp := rr.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors") {
		t.Fatalf("expected frame-ancestors CSP, got %q", csp)
	}
	if got := rr.Header().Get("X-Frame-Options"); got != "" {
		t.Fatalf("fleet rule: no X-Frame-Options header, got %q", got)
	}
	if got := rr.Header().Get("Referrer-Policy"); got == "" {
		t.Fatalf("expected Referrer-Policy to be set")
	}
}

func TestCircuitsAPIEndpoints(t *testing.T) {
	srv := NewServer(nil, "127.0.0.1:19081")
	defer srv.Stop()
	h := srv.Handler()

	// 1. GET /api/circuits
	req := httptest.NewRequest(http.MethodGet, "/api/circuits", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/circuits expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var snap map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &snap); err != nil {
		t.Fatalf("failed to decode /api/circuits JSON: %v", err)
	}
	if snap["wire_frame_size"] != float64(1280) {
		t.Fatalf("expected wire_frame_size=1280, got %v", snap["wire_frame_size"])
	}

	// 2. POST /api/circuits/config updates hop mode, shield, transport, chaff
	cfgReq := httptest.NewRequest(http.MethodPost, "/api/circuits/config",
		strings.NewReader(`{"hop_mode":"5hop","security_shield":"safest","transport":"quic-noise","chaff_level":"max"}`))
	cfgReq.Header.Set("Origin", "http://127.0.0.1:19081")
	cfgRR := httptest.NewRecorder()
	h.ServeHTTP(cfgRR, cfgReq)
	if cfgRR.Code != http.StatusOK {
		t.Fatalf("POST /api/circuits/config expected 200, got %d: %s", cfgRR.Code, cfgRR.Body.String())
	}
	var cfgResp struct {
		Status string `json:"status"`
		Config struct {
			HopMode        string `json:"hop_mode"`
			HopCount       int    `json:"hop_count"`
			SecurityShield string `json:"security_shield"`
			Transport      string `json:"transport"`
			ChaffLevel     string `json:"chaff_level"`
		} `json:"config"`
	}
	if err := json.Unmarshal(cfgRR.Body.Bytes(), &cfgResp); err != nil {
		t.Fatalf("decode config resp: %v", err)
	}
	if cfgResp.Config.HopMode != "paranoid-5hop" || cfgResp.Config.HopCount != 5 ||
		cfgResp.Config.SecurityShield != "safest" || cfgResp.Config.Transport != "quic-noise" ||
		cfgResp.Config.ChaffLevel != "max" {
		t.Fatalf("unexpected config after POST: %+v", cfgResp.Config)
	}

	// 3. POST /api/circuits/isolate creates isolated per-domain circuit
	isoReq := httptest.NewRequest(http.MethodPost, "/api/circuits/isolate",
		strings.NewReader(`{"domain":"vault.zoth"}`))
	isoRR := httptest.NewRecorder()
	h.ServeHTTP(isoRR, isoReq)
	if isoRR.Code != http.StatusOK {
		t.Fatalf("POST /api/circuits/isolate expected 200, got %d: %s", isoRR.Code, isoRR.Body.String())
	}
	if !strings.Contains(isoRR.Body.String(), `"vault.zoth"`) {
		t.Fatalf("expected vault.zoth in isolate response: %s", isoRR.Body.String())
	}

	// 4. POST /api/circuits/new-identity rotates identity and scrubs isolated sessions
	rotReq := httptest.NewRequest(http.MethodPost, "/api/circuits/new-identity", nil)
	rotRR := httptest.NewRecorder()
	h.ServeHTTP(rotRR, rotReq)
	if rotRR.Code != http.StatusOK {
		t.Fatalf("POST /api/circuits/new-identity expected 200, got %d: %s", rotRR.Code, rotRR.Body.String())
	}
	var rotResp struct {
		Status           string `json:"status"`
		ScrubbedSessions int    `json:"scrubbed_sessions"`
		IdentityEpoch    uint64 `json:"identity_epoch"`
		GuardPreserved   bool   `json:"guard_preserved"`
	}
	if err := json.Unmarshal(rotRR.Body.Bytes(), &rotResp); err != nil {
		t.Fatalf("decode rotate resp: %v", err)
	}
	if rotResp.Status != "rotated" || rotResp.ScrubbedSessions != 1 || rotResp.IdentityEpoch != 2 || !rotResp.GuardPreserved {
		t.Fatalf("unexpected new-identity response: %+v", rotResp)
	}

	// 5. Cross-origin CSRF write to /api/circuits/new-identity must be blocked with 403
	evilReq := httptest.NewRequest(http.MethodPost, "/api/circuits/new-identity", nil)
	evilReq.Header.Set("Origin", "https://evil.example")
	evilRR := httptest.NewRecorder()
	h.ServeHTTP(evilRR, evilReq)
	if evilRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on evil-origin POST /api/circuits/new-identity, got %d", evilRR.Code)
	}
}

func TestRateLimiterIgnoresSpoofedXFF(t *testing.T) {
	lim := NewIPRateLimiter(1.0, 1.0)
	handler := RateLimitMiddleware(lim, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req1 := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req1.RemoteAddr = "127.0.0.1:41001"
	req1.Header.Set("X-Forwarded-For", "1.2.3.4")
	rr1 := httptest.NewRecorder()
	handler.ServeHTTP(rr1, req1)
	if rr1.Code != http.StatusOK {
		t.Fatalf("first request expected 200, got %d", rr1.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req2.RemoteAddr = "127.0.0.1:41002"
	req2.Header.Set("X-Forwarded-For", "5.6.7.8")
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed X-Forwarded-For must not bypass loopback rate limit, got %d", rr2.Code)
	}
}

func TestSanitizeDispositionFilename(t *testing.T) {
	got := sanitizeDispositionFilename("../../evil\"\r\nX-Injected: 1.txt")
	if strings.ContainsAny(got, "\"\r\n/\\") {
		t.Fatalf("unsafe characters leaked into Content-Disposition filename: %q", got)
	}
}
