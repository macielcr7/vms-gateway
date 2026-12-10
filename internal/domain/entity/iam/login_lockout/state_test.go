package loginlockout

import (
	"testing"
	"time"
)

func TestStateFields(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	state := State{
		Active:           true,
		FailuresInWindow: 3,
		LockoutLevel:     2,
		LockedUntil:      now.Add(time.Minute),
		RetryAfter:       time.Minute,
	}

	if !state.Active || state.FailuresInWindow != 3 || state.LockoutLevel != 2 {
		t.Fatalf("state=%+v", state)
	}
	if state.LockedUntil.IsZero() || state.RetryAfter != time.Minute {
		t.Fatalf("state=%+v", state)
	}
}
