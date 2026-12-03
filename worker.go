package ratelimiter

import (
	"context"
	"time"
)

func worker(
	ctx context.Context,
	interval time.Duration,
	callback func(),
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			callback()

		case <-ctx.Done():
			return
		}
	}
}
