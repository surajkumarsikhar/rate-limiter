package ratelimiter

import (
	"testing"
	"time"
)

func TestFixedWindowBoundaries(t *testing.T) {
	now := time.Unix(0, 0)
	l := fixture(t, AlgorithmFixedWindow, 2, func() time.Time { return now })
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") {
		t.Fatal("quota")
	}
	now = now.Add(10*time.Second - time.Nanosecond)
	sweep(l)
	if l.Allow("a") {
		t.Fatal("early expiration")
	}
	now = now.Add(time.Nanosecond)
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") {
		t.Fatal("boundary reset")
	}
}

func TestSlidingCounterWeightedBoundaries(t *testing.T) {
	now := time.Unix(0, 0)
	l := fixture(t, AlgorithmSlidingWindowCounter, 4, func() time.Time { return now })
	for i := 0; i < 4; i++ {
		if !l.Allow("a") {
			t.Fatal("initial quota")
		}
	}
	for _, step := range []struct {
		at    time.Duration
		allow bool
	}{
		{10 * time.Second, false}, {12500*time.Millisecond - time.Nanosecond, false},
		{12500 * time.Millisecond, true}, {12500 * time.Millisecond, false},
		{15 * time.Second, true}, {17500 * time.Millisecond, true},
		{20 * time.Second, true}, {20 * time.Second, false}, {40 * time.Second, true},
	} {
		now = time.Unix(0, 0).Add(step.at)
		if got := l.Allow("a"); got != step.allow {
			t.Fatalf("at %v got %v want %v", step.at, got, step.allow)
		}
	}
}

func TestCounterCleanupKeepsPreviousWindow(t *testing.T) {
	now := time.Unix(0, 0)
	l := fixture(t, AlgorithmSlidingWindowCounter, 1, func() time.Time { return now })
	l.Allow("a")
	now = now.Add(10 * time.Second)
	sweep(l)
	if stateCount(l) != 1 || l.Allow("a") {
		t.Fatal("previous count erased")
	}
	now = now.Add(10 * time.Second)
	sweep(l)
	if stateCount(l) != 0 || !l.Allow("a") {
		t.Fatal("idle state not reset")
	}
}

func TestCounterLargeProducts(t *testing.T) {
	duration := time.Duration(1<<63 - 1)
	now := time.Unix(0, 0).Truncate(duration)
	limit := int(^uint(0) >> 1)
	s, err := newSlidingWindowCounterWithClock(duration, limit, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	s.userStates["a"] = &SlidingWindowCounterState{windowStart: now, previousCount: limit}
	if s.Allow("a") {
		t.Fatal("overflow granted at full weighted count")
	}
	now = now.Add(duration / 2)
	if !s.Allow("a") {
		t.Fatal("overflow rejected half weighted count")
	}
	now = now.Add(duration).Add(duration)
	if !s.Allow("a") {
		t.Fatal("long jump did not reset")
	}
}

func TestLeakyBucketFractionalDrain(t *testing.T) {
	now := time.Unix(0, 0)
	l := fixture(t, AlgorithmLeakyBucket, 3, func() time.Time { return now }).(*LeakyBucket)
	for _, step := range []struct {
		at    time.Duration
		allow bool
		load  float64
	}{
		{0, true, 1}, {0, true, 2}, {0, true, 3}, {0, false, 3},
		{250 * time.Millisecond, false, 2.5}, {500 * time.Millisecond, true, 3},
		{500 * time.Millisecond, false, 3}, {time.Second, true, 3}, {10 * time.Second, true, 1},
	} {
		now = time.Unix(0, 0).Add(step.at)
		if got := l.Allow("a"); got != step.allow {
			t.Fatalf("at %v got %v", step.at, got)
		}
		if got := l.userStates["a"].load; got != step.load {
			t.Fatalf("load %v want %v", got, step.load)
		}
	}
}

func TestBucketFractionalRate(t *testing.T) {
	for _, a := range []Algorithm{AlgorithmTokenBucket, AlgorithmLeakyBucket} {
		now := time.Unix(0, 0)
		c := testConfig(a, 1)
		if a == AlgorithmTokenBucket {
			c.RefillRate = 0.5
		} else {
			c.LeakRate = 0.5
		}
		l, err := newConfigured(c, func() time.Time { return now }, false)
		if err != nil {
			t.Fatal(err)
		}
		if !l.Allow("a") {
			t.Fatal("first")
		}
		now = now.Add(time.Second)
		sweep(l)
		if stateCount(l) != 1 || l.Allow("a") {
			t.Fatal("fractional space allowed request")
		}
		now = now.Add(time.Second)
		if !l.Allow("a") {
			t.Fatal("full unit not available")
		}
	}
}

func TestSlidingLogLazyGrowthAndWrap(t *testing.T) {
	now := time.Unix(0, 0)
	l := fixture(t, AlgorithmSlidingWindowLog, 1000000, func() time.Time { return now }).(*SlidingWindowLog)
	l.Allow("a")
	if l.userStates["a"].timestamps.Cap() != 8 {
		t.Fatal("excessive upfront allocation")
	}
	for i := 0; i < 40; i++ {
		l.Allow("a")
	}
	if l.userStates["a"].timestamps.Len() != 41 {
		t.Fatal("growth lost timestamps")
	}
	now = now.Add(10 * time.Second)
	if !l.Allow("a") || l.userStates["a"].timestamps.Len() != 1 {
		t.Fatal("expiration after growth")
	}
	// Grow a wrapped buffer and verify chronology is preserved.
	r := NewRingBuffer[int](4)
	for i := 0; i < 4; i++ {
		r.Push(i)
	}
	r.Pop()
	r.Pop()
	r.Push(4)
	r.Push(5)
	r.grow(8)
	for _, want := range []int{2, 3, 4, 5} {
		if got, ok := r.Pop(); !ok || got != want {
			t.Fatal("grow reordered FIFO")
		}
	}
}

func TestRingBufferZeroAndReferences(t *testing.T) {
	var zero RingBuffer[*int]
	if zero.Push(nil) {
		t.Fatal("zero-capacity push")
	}
	if _, ok := zero.Pop(); ok {
		t.Fatal("empty pop")
	}
	r := NewRingBuffer[*int](1)
	n := 3
	r.Push(&n)
	r.Pop()
	if r.data[0] != nil {
		t.Fatal("reference retained")
	}
}
