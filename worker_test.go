package ratelimiter

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLifecycleStartAndClose(t *testing.T) {
	var l lifecycle
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int64
	callback := func() {
		if calls.Add(1) == 1 {
			close(entered)
		}
		<-release
	}
	for i := 0; i < 10; i++ {
		l.start(time.Millisecond, callback)
	}
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not start")
	}
	done := make(chan struct{})
	go func() { l.Close(); close(done) }()
	select {
	case <-done:
		t.Fatal("Close returned before callback finished")
	default:
	}
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Close deadlocked")
	}
	before := calls.Load()
	l.start(time.Millisecond, func() { t.Error("worker restarted") })
	l.Close()
	if calls.Load() != before {
		t.Fatal("callback ran after Close")
	}
}

func TestLifecycleConcurrentStartClose(t *testing.T) {
	for iteration := 0; iteration < 50; iteration++ {
		var l lifecycle
		var wg sync.WaitGroup
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); l.start(time.Hour, func() {}); l.Close() }()
		}
		wg.Wait()
		l.Close()
	}
	var l lifecycle
	l.Close()
	l.start(time.Nanosecond, func() { t.Error("started after Close") })
	if l.done != nil {
		t.Fatal("closed lifecycle started worker")
	}
}
