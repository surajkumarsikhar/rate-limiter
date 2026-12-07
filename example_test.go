package ratelimiter_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

	ratelimiter "github.com/surajkumarsikhar/rate-limiter"
)

func ExampleNewLimiter() {
	limiter, err := ratelimiter.NewLimiter(ratelimiter.Config{
		Algorithm: ratelimiter.AlgorithmTokenBucket, Capacity: 100, RefillRate: 10,
	})
	if err != nil {
		panic(err)
	}
	defer limiter.Close()
	fmt.Println(limiter.Allow("user123"))
	// Output: true
}

func ExampleNewFixedWindow() {
	limiter, err := ratelimiter.NewFixedWindow(time.Minute, 100)
	if err != nil {
		panic(err)
	}
	defer limiter.Close()
	fmt.Println(limiter.Allow("user123"))
	// Output: true
}

func ExampleNewTokenBucket() {
	limiter, err := ratelimiter.NewTokenBucket(100, 10, time.Minute)
	if err != nil {
		panic(err)
	}
	defer limiter.Close()
	fmt.Println(limiter.Allow("user123"))
	// Output: true
}

func ExampleNewSlidingWindowLog() {
	limiter, err := ratelimiter.NewSlidingWindowLog(time.Minute, 100)
	if err != nil {
		panic(err)
	}
	defer limiter.Close()
	fmt.Println(limiter.Allow("user123"))
	// Output: true
}

func ExampleNewSlidingWindowCounter() {
	limiter, err := ratelimiter.NewSlidingWindowCounter(time.Minute, 100)
	if err != nil {
		panic(err)
	}
	defer limiter.Close()
	fmt.Println(limiter.Allow("user123"))
	// Output: true
}

func ExampleNewLeakyBucket() {
	limiter, err := ratelimiter.NewLeakyBucket(100, 10, time.Minute)
	if err != nil {
		panic(err)
	}
	defer limiter.Close()
	fmt.Println(limiter.Allow("user123"))
	// Output: true
}

func ExampleMiddleware() {
	limiter, err := ratelimiter.NewFixedWindow(time.Minute, 100)
	if err != nil {
		panic(err)
	}
	defer limiter.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := ratelimiter.Middleware(limiter, ratelimiter.MiddlewareOptions{})(mux)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/api", nil))
	fmt.Println(response.Code)
	// Output: 204
}
