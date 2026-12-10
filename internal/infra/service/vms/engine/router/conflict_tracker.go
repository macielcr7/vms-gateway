package router

import (
	"container/list"
	"sync"
	"time"
)

const maxTrackedConflictDVRs = 4096

type ConflictTracker struct {
	mu        sync.Mutex
	now       func() time.Time
	threshold int
	window    time.Duration
	cooldown  time.Duration
	items     map[uint64]*list.Element
	recency   list.List
}

type conflictTrackerItem struct {
	dvrID       uint64
	events      []time.Time
	lastEmitted time.Time
	expiresAt   time.Time
}

func NewConflictTracker(threshold int, window, cooldown time.Duration) *ConflictTracker {
	if threshold <= 0 || window <= 0 {
		return nil
	}
	if cooldown < 0 {
		cooldown = 0
	}

	return &ConflictTracker{
		now:       time.Now,
		threshold: threshold,
		window:    window,
		cooldown:  cooldown,
		items:     make(map[uint64]*list.Element),
	}
}

func (t *ConflictTracker) Record(dvrID uint64) (bool, int) {
	if t == nil || dvrID == 0 {
		return false, 0
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	ts := t.now()
	for oldest := t.recency.Back(); oldest != nil && oldest.Value.(*conflictTrackerItem).expiresAt.Before(ts); oldest = t.recency.Back() {
		t.remove(oldest)
	}
	element := t.items[dvrID]
	if element == nil {
		if len(t.items) == maxTrackedConflictDVRs {
			t.remove(t.recency.Back())
		}
		element = t.recency.PushFront(&conflictTrackerItem{dvrID: dvrID})
		t.items[dvrID] = element
	} else {
		t.recency.MoveToFront(element)
	}
	item := element.Value.(*conflictTrackerItem)
	item.expiresAt = ts.Add(max(t.window, t.cooldown))
	windowStart := ts.Add(-t.window)

	for len(item.events) > 0 && item.events[0].Before(windowStart) {
		item.events = item.events[1:]
	}
	// Only the most recent threshold events can affect the next decision.
	if len(item.events) == t.threshold {
		copy(item.events, item.events[1:])
		item.events[len(item.events)-1] = ts
	} else {
		item.events = append(item.events, ts)
	}
	count := len(item.events)

	shouldEmit := count >= t.threshold
	if shouldEmit && !item.lastEmitted.IsZero() && ts.Sub(item.lastEmitted) < t.cooldown {
		shouldEmit = false
	}
	if shouldEmit {
		item.lastEmitted = ts
	}

	return shouldEmit, count
}

func (t *ConflictTracker) remove(element *list.Element) {
	delete(t.items, element.Value.(*conflictTrackerItem).dvrID)
	t.recency.Remove(element)
}
