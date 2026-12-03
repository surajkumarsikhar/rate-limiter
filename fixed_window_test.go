package ratelimiter

import (
	"testing"
	"time"
)

func TestCleanupShutdown(t *testing.T) {
	r, err := New(10*time.Second, 5)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(r.Close)

	r.Close()
	r.Close()
}
