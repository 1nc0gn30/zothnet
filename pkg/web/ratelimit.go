package web

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// clientBucket tracks tokens for an IP address
type clientBucket struct {
	tokens     float64
	lastRefill time.Time
}

// IPRateLimiter implements a token bucket rate limiter per client IP
type IPRateLimiter struct {
	mu         sync.Mutex
	clients    map[string]*clientBucket
	rate       float64 // tokens per second
	capacity   float64 // maximum token capacity
	lastClean  time.Time
}

// NewIPRateLimiter creates a new rate limiter
// rate: tokens added per second
// capacity: maximum burst allowed
func NewIPRateLimiter(rate, capacity float64) *IPRateLimiter {
	return &IPRateLimiter{
		clients:   make(map[string]*clientBucket),
		rate:      rate,
		capacity:  capacity,
		lastClean: time.Now(),
	}
}

// extractIP extracts the IP address without port from RemoteAddr or X-Forwarded-For
func extractIP(r *http.Request) string {
	xfwd := r.Header.Get("X-Forwarded-For")
	if xfwd != "" {
		parts := strings.Split(xfwd, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Allow checks if the request from the client IP is allowed
func (lim *IPRateLimiter) Allow(ip string) bool {
	lim.mu.Lock()
	defer lim.mu.Unlock()

	now := time.Now()

	// Periodic cleanup of idle clients every 5 minutes
	if now.Sub(lim.lastClean) > 5*time.Minute {
		for k, b := range lim.clients {
			if now.Sub(b.lastRefill) > 10*time.Minute {
				delete(lim.clients, k)
			}
		}
		lim.lastClean = now
	}

	b, exists := lim.clients[ip]
	if !exists {
		lim.clients[ip] = &clientBucket{
			tokens:     lim.capacity - 1.0,
			lastRefill: now,
		}
		return true
	}

	// Refill tokens based on elapsed time
	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens += elapsed * lim.rate
	if b.tokens > lim.capacity {
		b.tokens = lim.capacity
	}
	b.lastRefill = now

	if b.tokens >= 1.0 {
		b.tokens -= 1.0
		return true
	}

	return false
}

// RateLimitMiddleware returns an HTTP middleware that enforces the rate limit
func RateLimitMiddleware(limiter *IPRateLimiter, next http.Handler) http.Handler {
	if limiter == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := extractIP(r)
		if !limiter.Allow(ip) {
			w.Header().Set("Retry-After", "1")
			http.Error(w, `{"error":"rate limit exceeded, slow down"}`, http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
