package loginlockout

import "time"

type State struct {
	Active           bool
	FailuresInWindow uint32
	LockoutLevel     uint32
	LockedUntil      time.Time
	RetryAfter       time.Duration
}
