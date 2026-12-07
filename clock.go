package ratelimiter

import "time"

// limiterClock is sampled only while holding the owning algorithm's mutex.
// A limiter-wide high-water mark also protects keys recreated after cleanup.
type limiterClock struct {
	now  func() time.Time
	last time.Time
	set  bool
}

func (c *limiterClock) read() time.Time {
	// Window alignment is wall-clock based. Strip monotonic readings so all
	// algorithms apply the same rollback policy, including real clock steps.
	now := c.now().Round(0)
	if c.set && now.Before(c.last) {
		return c.last
	}
	c.last, c.set = now, true
	return now
}
