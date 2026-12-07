package ratelimiter

import (
	"context"
	"sync"
	"time"
)

// lifecycle owns at most one worker. Never copy after first use.
// Its mutex is independent of the algorithm mutex: Close waits unlocked.
type lifecycle struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
}

func (l *lifecycle) start(interval time.Duration, callback func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.done != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.done = make(chan struct{})
	go func() {
		defer close(l.done)
		worker(ctx, interval, callback)
	}()
}

// Close stops automatic cleanup and waits for the worker to finish. It is safe
// to call repeatedly or concurrently with Allow and other Close calls. Allow
// remains usable after Close; idle keys then require discarding the limiter.
func (l *lifecycle) Close() {
	l.mu.Lock()
	l.closed = true
	if l.cancel != nil {
		l.cancel()
	}
	done := l.done
	l.mu.Unlock()
	if done != nil {
		<-done
	}
}

func worker(ctx context.Context, interval time.Duration, callback func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			callback()
		}
	}
}
