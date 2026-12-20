package limiter

import "time"

// Clock provides the current time.
type Clock interface {
	Now() time.Time
}

// SystemClock uses the system clock.
type SystemClock struct{}

func (SystemClock) Now() time.Time {
	return time.Now()
}
