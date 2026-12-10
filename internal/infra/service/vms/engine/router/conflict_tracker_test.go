package router

import (
	"testing"
	"time"
)

func TestConflictTracker_TriggersWhenThresholdReached(t *testing.T) {
	tracker := NewConflictTracker(3, time.Minute, 5*time.Minute)
	if tracker == nil {
		t.Fatalf("expected tracker")
	}

	base := time.Date(2026, time.March, 9, 12, 0, 0, 0, time.UTC)
	current := base
	tracker.now = func() time.Time { return current }

	for i := 0; i < 2; i++ {
		triggered, count := tracker.Record(10)
		if triggered {
			t.Fatalf("unexpected trigger on count=%d", count)
		}
		current = current.Add(10 * time.Second)
	}

	triggered, count := tracker.Record(10)
	if !triggered {
		t.Fatalf("expected trigger on threshold count=%d", count)
	}
	if count != 3 {
		t.Fatalf("count=%d want 3", count)
	}
}

func TestConflictTracker_AppliesCooldown(t *testing.T) {
	tracker := NewConflictTracker(2, 10*time.Minute, 5*time.Minute)
	if tracker == nil {
		t.Fatalf("expected tracker")
	}

	base := time.Date(2026, time.March, 9, 12, 0, 0, 0, time.UTC)
	current := base
	tracker.now = func() time.Time { return current }

	if triggered, _ := tracker.Record(10); triggered {
		t.Fatalf("unexpected first trigger")
	}
	if triggered, _ := tracker.Record(10); !triggered {
		t.Fatalf("expected second event to trigger")
	}

	current = current.Add(30 * time.Second)
	if triggered, count := tracker.Record(10); triggered {
		t.Fatalf("unexpected trigger during cooldown count=%d", count)
	}

	current = current.Add(5 * time.Minute)
	if triggered, _ := tracker.Record(10); !triggered {
		t.Fatalf("expected trigger after cooldown")
	}
}

func TestConflictTracker_PrunesOutsideWindow(t *testing.T) {
	tracker := NewConflictTracker(2, 30*time.Second, time.Minute)
	if tracker == nil {
		t.Fatalf("expected tracker")
	}

	base := time.Date(2026, time.March, 9, 12, 0, 0, 0, time.UTC)
	current := base
	tracker.now = func() time.Time { return current }

	if triggered, _ := tracker.Record(10); triggered {
		t.Fatalf("unexpected first trigger")
	}

	current = current.Add(31 * time.Second)
	if triggered, count := tracker.Record(10); triggered {
		t.Fatalf("unexpected trigger after prune count=%d", count)
	}
}

func TestConflictTracker_BoundsHistoryAndExpiresDVRKeys(t *testing.T) {
	const threshold = 5
	tracker := NewConflictTracker(threshold, time.Minute, 5*time.Minute)
	current := time.Date(2026, time.March, 9, 12, 0, 0, 0, time.UTC)
	tracker.now = func() time.Time { return current }

	for id := uint64(1); id <= 2*maxTrackedConflictDVRs; id++ {
		tracker.Record(id)
	}
	if len(tracker.items) != maxTrackedConflictDVRs || tracker.items[1] != nil {
		t.Fatalf("churn retained %d keys, first DVR tracked=%t", len(tracker.items), tracker.items[1] != nil)
	}
	for range 10000 {
		tracker.Record(2 * maxTrackedConflictDVRs)
	}
	item := tracker.items[2*maxTrackedConflictDVRs].Value.(*conflictTrackerItem)
	if len(item.events) != threshold {
		t.Fatalf("history retained %d events, want %d", len(item.events), threshold)
	}
	before := len(tracker.items)
	current = current.Add(5*time.Minute + time.Millisecond)
	if _, count := tracker.Record(2 * maxTrackedConflictDVRs); count != 1 || len(tracker.items) != 1 {
		t.Fatalf("expiry left %d keys and %d conflicts", len(tracker.items), count)
	}
	t.Logf("%d unique DVRs retained %d keys during churn and %d after expiry", 2*maxTrackedConflictDVRs, before, len(tracker.items))
}
