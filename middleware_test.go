package ratelimiter

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMiddleware(t *testing.T) {
	l := fixture(t, AlgorithmFixedWindow, 1, func() time.Time { return time.Unix(0, 0) })
	handler := Middleware(l, MiddlewareOptions{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, step := range []struct {
		remote, forwarded string
		status            int
	}{
		{"192.0.2.1:1000", "", 204}, {"192.0.2.1:2000", "203.0.113.1", 429},
		{"192.0.2.2:1000", "", 204}, {"[2001:db8::1]:1000", "", 204},
		{"[2001:0db8::1]:2000", "", 429}, {"bad", "", 400}, {"example.com:1000", "", 400},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = step.remote
		r.Header.Set("X-Forwarded-For", step.forwarded)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != step.status {
			t.Fatalf("%s: status %d want %d", step.remote, w.Code, step.status)
		}
		if w.Header().Get("Retry-After") != "" {
			t.Fatal("inaccurate retry header")
		}
	}
}

func TestMiddlewareCustomIdentityAndRejection(t *testing.T) {
	l := fixture(t, AlgorithmTokenBucket, 1, func() time.Time { return time.Unix(0, 0) })
	key := func(r *http.Request) (string, error) {
		if r.Header.Get("X-User") == "error" {
			return "", errors.New("private detail")
		}
		return r.Header.Get("X-User"), nil
	}
	handler := Middleware(l, MiddlewareOptions{Key: key, Rejected: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) })})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, step := range []struct {
		key    string
		status int
	}{{"", 400}, {"error", 400}, {"a", 204}, {"a", 503}, {"b", 204}} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-User", step.key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != step.status {
			t.Fatalf("%q: got %d", step.key, w.Code)
		}
	}
	if stateCount(l) != 2 {
		t.Fatal("invalid identity consumed quota")
	}
}

func TestMiddlewareConcurrent(t *testing.T) {
	l := fixture(t, AlgorithmSlidingWindowLog, 10, func() time.Time { return time.Unix(0, 0) })
	var accepted atomic.Int64
	handler := Middleware(l, MiddlewareOptions{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { accepted.Add(1) }))
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		}()
	}
	wg.Wait()
	if accepted.Load() != 10 {
		t.Fatalf("accepted %d", accepted.Load())
	}
}

func TestMiddlewareNilInputs(t *testing.T) {
	for _, f := range []func(){
		func() { Middleware(nil, MiddlewareOptions{}) },
		func() { l := fixture(t, AlgorithmFixedWindow, 1, time.Now); Middleware(l, MiddlewareOptions{})(nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("expected programming-error panic")
				}
			}()
			f()
		}()
	}
}
