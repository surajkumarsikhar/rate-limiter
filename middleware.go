package ratelimiter

import (
	"fmt"
	"net"
	"net/http"
)

// KeyFunc extracts a trusted identity. Empty keys or errors receive HTTP 400.
// It must be safe for concurrent calls. Authenticate before extracting user IDs.
type KeyFunc func(*http.Request) (string, error)

// MiddlewareOptions customizes identity and rate-limit rejection behavior.
type MiddlewareOptions struct {
	// Key defaults to RemoteIP. Proxy headers are never trusted automatically.
	Key KeyFunc
	// Rejected defaults to HTTP 429. It must be safe for concurrent calls.
	Rejected http.Handler
}

// RemoteIP extracts the peer IP from RemoteAddr. It ignores forwarded headers.
// Invalid addresses return an error. IPv6 addresses are normalized.
func RemoteIP(r *http.Request) (string, error) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "", fmt.Errorf("ratelimiter: invalid remote address: %w", err)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return "", fmt.Errorf("ratelimiter: remote address is not an IP")
	}
	return ip.String(), nil
}

// Middleware wraps an HTTP handler with admission control. It does not own or
// close limiter. Nil limiter or next handler is a programming error and panics;
// an interface containing a typed nil is also invalid. No rate-limit headers
// are emitted because the Limiter interface does not expose accurate timing.
func Middleware(limiter Limiter, options MiddlewareOptions) func(http.Handler) http.Handler {
	if limiter == nil {
		panic("ratelimiter: nil limiter")
	}
	key := options.Key
	if key == nil {
		key = RemoteIP
	}
	rejected := options.Rejected
	if rejected == nil {
		rejected = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
		})
	}
	return func(next http.Handler) http.Handler {
		if next == nil {
			panic("ratelimiter: nil next handler")
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity, err := key(r)
			if err != nil || identity == "" {
				http.Error(w, "Invalid request identity", http.StatusBadRequest)
				return
			}
			if !limiter.Allow(identity) {
				rejected.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
