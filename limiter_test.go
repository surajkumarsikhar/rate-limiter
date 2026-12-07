package ratelimiter

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var algorithms = []Algorithm{AlgorithmFixedWindow, AlgorithmTokenBucket, AlgorithmSlidingWindowLog, AlgorithmSlidingWindowCounter, AlgorithmLeakyBucket}

func testConfig(a Algorithm, limit int) Config {
	c := Config{Algorithm: a}
	switch a {
	case AlgorithmTokenBucket:
		c.Capacity, c.RefillRate = limit, 2
	case AlgorithmLeakyBucket:
		c.Capacity, c.LeakRate = limit, 2
	default:
		c.Window, c.Limit = 10*time.Second, limit
	}
	return c
}

func fixture(t testing.TB, a Algorithm, limit int, now func() time.Time) Limiter {
	t.Helper()
	l, err := newConfigured(testConfig(a, limit), now, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l
}

func sweep(l Limiter) {
	switch r := l.(type) {
	case *FixedWindow:
		r.cleanup()
	case *TokenBucket:
		r.cleanup()
	case *SlidingWindowLog:
		r.cleanup()
	case *SlidingWindowCounter:
		r.cleanup()
	case *LeakyBucket:
		r.cleanup()
	}
}

func stateCount(l Limiter) int {
	switch r := l.(type) {
	case *FixedWindow:
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(r.userStates)
	case *TokenBucket:
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(r.userStates)
	case *SlidingWindowLog:
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(r.userStates)
	case *SlidingWindowCounter:
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(r.userStates)
	case *LeakyBucket:
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(r.userStates)
	}
	panic("unknown limiter")
}

func TestAllAlgorithmsQuotaIsolationAndCleanup(t *testing.T) {
	for _, a := range algorithms {
		t.Run(string(a), func(t *testing.T) {
			now := time.Unix(0, 0)
			l := fixture(t, a, 3, func() time.Time { return now })
			for _, key := range []string{"a", "b", ""} {
				for i := 0; i < 3; i++ {
					if !l.Allow(key) {
						t.Fatalf("request %d for %q rejected", i, key)
					}
				}
				for i := 0; i < 10; i++ {
					if l.Allow(key) {
						t.Fatal("over quota")
					}
				}
			}
			sweep(l)
			if stateCount(l) != 3 {
				t.Fatal("cleanup lost active quotas")
			}
			if l.Allow("a") {
				t.Fatal("cleanup reset quota")
			}
			now = now.Add(time.Hour)
			sweep(l)
			if stateCount(l) != 0 {
				t.Fatal("idle state retained")
			}
			// Clock rollback after deletion must not create a quota reset exploit.
			now = time.Unix(0, 0)
			for i := 0; i < 3; i++ {
				if !l.Allow("a") {
					t.Fatal("fresh quota unavailable")
				}
			}
			now = time.Unix(0, 0).Add(time.Hour)
			if l.Allow("a") {
				t.Fatal("cleanup plus rollback granted extra quota")
			}
		})
	}
}

func TestAllAlgorithmsBackwardClock(t *testing.T) {
	for _, a := range algorithms {
		t.Run(string(a), func(t *testing.T) {
			now := time.Unix(100, 0)
			l := fixture(t, a, 2, func() time.Time { return now })
			if !l.Allow("a") || !l.Allow("a") {
				t.Fatal("initial quota")
			}
			now = now.Add(-time.Hour)
			sweep(l)
			if l.Allow("a") {
				t.Fatal("rollback restored quota")
			}
			now = time.Unix(100, 0)
			if l.Allow("a") {
				t.Fatal("catch-up double counted time")
			}
			now = now.Add(time.Hour)
			if !l.Allow("a") {
				t.Fatal("forward time did not recover")
			}
		})
	}
}

func TestAllAlgorithmsConcurrentQuotaAndClose(t *testing.T) {
	for _, a := range algorithms {
		t.Run(string(a), func(t *testing.T) {
			l := fixture(t, a, 17, func() time.Time { return time.Unix(0, 0) })
			var wg sync.WaitGroup
			var accepted atomic.Int64
			for i := 0; i < 200; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if l.Allow("a") {
						accepted.Add(1)
					}
					l.Close()
					sweep(l)
				}()
			}
			wg.Wait()
			if accepted.Load() != 17 {
				t.Fatalf("accepted %d, want 17", accepted.Load())
			}
			if !l.Allow("post-close") {
				t.Fatal("Close must preserve Allow")
			}
		})
	}
}

func TestFactoryAndValidation(t *testing.T) {
	now := func() time.Time { return time.Unix(0, 0) }
	for _, a := range algorithms {
		t.Run(string(a), func(t *testing.T) {
			c := testConfig(a, 1)
			l, err := NewLimiter(c)
			if err != nil {
				t.Fatal(err)
			}
			l.Close()
			c.CleanupInterval = time.Millisecond
			l, err = NewLimiter(c)
			if err != nil {
				t.Fatal(err)
			}
			l.Close()
			if _, err := newConfigured(c, nil, false); err == nil {
				t.Fatal("nil clock accepted")
			}
			c.CleanupInterval = -1
			if _, err := NewLimiter(c); err == nil {
				t.Fatal("negative interval accepted")
			}
		})
	}
	invalid := []Config{{}, {Algorithm: "invalid"}}
	for _, a := range algorithms {
		c := testConfig(a, 0)
		invalid = append(invalid, c)
		c = testConfig(a, -1)
		invalid = append(invalid, c)
		c = testConfig(a, 1)
		switch a {
		case AlgorithmTokenBucket, AlgorithmLeakyBucket:
			d := c
			d.Window = time.Second
			invalid = append(invalid, d)
			d = c
			d.Limit = 1
			invalid = append(invalid, d)
			d = c
			if a == AlgorithmTokenBucket {
				d.LeakRate = 1
			} else {
				d.RefillRate = 1
			}
			invalid = append(invalid, d)
			for _, rate := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
				d = c
				if a == AlgorithmTokenBucket {
					d.RefillRate = rate
				} else {
					d.LeakRate = rate
				}
				invalid = append(invalid, d)
			}
			if uint64(^uint(0)>>1) > 1<<53 {
				d = c
				large := uint64(1<<53) + 1
				d.Capacity = int(large)
				invalid = append(invalid, d)
			}
		default:
			d := c
			d.Window = 0
			invalid = append(invalid, d)
			d = c
			d.Window = -1
			invalid = append(invalid, d)
			d = c
			d.Capacity = 1
			invalid = append(invalid, d)
			d = c
			d.RefillRate = math.NaN()
			invalid = append(invalid, d)
			d = c
			d.LeakRate = 1
			invalid = append(invalid, d)
		}
	}
	for _, c := range invalid {
		if l, err := newConfigured(c, now, false); err == nil {
			l.Close()
			t.Errorf("accepted invalid config %+v", c)
		}
	}
}

func TestConstructorsRejectInvalid(t *testing.T) {
	windows := []func(time.Duration, int) (Limiter, error){
		func(w time.Duration, n int) (Limiter, error) { return NewFixedWindow(w, n) },
		func(w time.Duration, n int) (Limiter, error) { return NewSlidingWindowLog(w, n) },
		func(w time.Duration, n int) (Limiter, error) { return NewSlidingWindowCounter(w, n) },
	}
	for _, construct := range windows {
		for _, v := range []struct {
			w time.Duration
			n int
		}{{0, 1}, {time.Second, 0}, {-1, 1}, {time.Second, -1}} {
			if _, err := construct(v.w, v.n); err == nil {
				t.Fatal("invalid window configuration accepted")
			}
		}
	}
	for _, construct := range []func(int, float64, time.Duration) (Limiter, error){
		func(n int, r float64, d time.Duration) (Limiter, error) { return NewTokenBucket(n, r, d) },
		func(n int, r float64, d time.Duration) (Limiter, error) { return NewLeakyBucket(n, r, d) },
	} {
		for _, v := range []struct {
			n int
			r float64
			d time.Duration
		}{{0, 1, time.Second}, {1, 0, time.Second}, {1, 1, 0}, {1, math.NaN(), time.Second}} {
			if _, err := construct(v.n, v.r, v.d); err == nil {
				t.Fatal("invalid bucket configuration accepted")
			}
		}
	}
}

func TestAutomaticCleanupAllAlgorithms(t *testing.T) {
	for _, a := range algorithms {
		t.Run(string(a), func(t *testing.T) {
			var nanos atomic.Int64
			c := testConfig(a, 1)
			c.CleanupInterval = time.Millisecond
			l, err := newConfigured(c, func() time.Time { return time.Unix(0, nanos.Load()) }, true)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(l.Close)
			l.Allow("a")
			nanos.Store(int64(time.Hour))
			deadline := time.NewTimer(3 * time.Second)
			defer deadline.Stop()
			poll := time.NewTicker(time.Millisecond)
			defer poll.Stop()
			for stateCount(l) != 0 {
				select {
				case <-deadline.C:
					t.Fatal("automatic cleanup did not run")
				case <-poll.C:
				}
			}
			var wg sync.WaitGroup
			for i := 0; i < 20; i++ {
				wg.Add(1)
				go func() { defer wg.Done(); l.Allow("live"); l.Close() }()
			}
			done := make(chan struct{})
			go func() { wg.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("concurrent Close stuck")
			}
		})
	}
}

func TestWindowTimesOutsideUnixNanoRange(t *testing.T) {
	for _, a := range []Algorithm{AlgorithmFixedWindow, AlgorithmSlidingWindowCounter, AlgorithmSlidingWindowLog} {
		for _, year := range []int{1600, 2500} {
			t.Run(string(a)+time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006"), func(t *testing.T) {
				now := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
				l := fixture(t, a, 1, func() time.Time { return now })
				if !l.Allow("a") || l.Allow("a") {
					t.Fatal("quota")
				}
				now = now.Add(time.Minute)
				if !l.Allow("a") {
					t.Fatal("time overflow")
				}
			})
		}
	}
}
