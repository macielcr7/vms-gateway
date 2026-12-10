package ratelimit

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestLimiterAllowsAndBlocks(t *testing.T) {
	l := New(1, 2) // 1 rps, burst 2
	now := time.Unix(1000, 0)

	if !l.Allow("k", now) {
		t.Fatalf("expected allow #1")
	}
	if !l.Allow("k", now) {
		t.Fatalf("expected allow #2 (burst)")
	}
	if l.Allow("k", now) {
		t.Fatalf("expected block")
	}

	// after 1s, allow one more
	if !l.Allow("k", now.Add(1*time.Second)) {
		t.Fatalf("expected allow after refill")
	}
}

func TestLimiterAllow_NilReceiverAllows(t *testing.T) {
	var l *Limiter
	if !l.Allow("k", time.Unix(1000, 0)) {
		t.Fatalf("expected nil limiter to allow")
	}
}

func TestLimiterExpiresInactiveKeys(t *testing.T) {
	l := NewWithLimits(1, 1, time.Second, 1)
	now := time.Unix(1000, 0)

	if !l.Allow("client", now) {
		t.Fatal("expected initial request to pass")
	}
	if l.Allow("client", now) {
		t.Fatal("expected exhausted bucket to block")
	}
	if !l.Allow("client", now.Add(time.Second)) {
		t.Fatal("expected request to pass after the inactive key expired")
	}
	if got := l.keyCount.Load(); got != 1 {
		t.Fatalf("key count=%d want=1", got)
	}
}

func TestLimiterBoundsKeysAndUsesSharedOverflowBudget(t *testing.T) {
	l := NewWithLimits(1, 1, time.Minute, 1)
	now := time.Unix(1000, 0)

	if !l.Allow("known", now) {
		t.Fatal("expected first known key to pass")
	}
	if !l.Allow("overflow-one", now) {
		t.Fatal("expected the shared overflow burst to admit one request")
	}
	if l.Allow("overflow-two", now) {
		t.Fatal("expected another unknown key to share the exhausted overflow budget")
	}
	if got := l.keyCount.Load(); got != 1 {
		t.Fatalf("resident key count=%d want=1", got)
	}
}

func TestLimiterSaturatedCacheReclaimsExpiredKeys(t *testing.T) {
	l := NewWithLimits(1, 1, time.Second, 1)
	now := time.Unix(1000, 0)
	if !l.Allow("old", now) {
		t.Fatal("expected initial key to pass")
	}
	if !l.Allow("new", now) {
		t.Fatal("expected overflow bucket to admit during saturation")
	}
	if !l.Allow("newer", now.Add(time.Second)) {
		t.Fatal("expected a new key to pass after inactive key reclamation")
	}
	if got := l.keyCount.Load(); got != 1 {
		t.Fatalf("resident key count=%d want=1", got)
	}
}

func TestLimiterKeyBudgetIsPerReplica(t *testing.T) {
	first := NewWithLimits(1, 1, time.Minute, 1)
	second := NewWithLimits(1, 1, time.Minute, 1)
	now := time.Unix(1000, 0)
	for i, limiter := range []*Limiter{first, second} {
		if !limiter.Allow("client", now) {
			t.Fatalf("replica %d should admit its local first request", i)
		}
		if limiter.Allow("client", now) {
			t.Fatalf("replica %d should enforce its local bucket", i)
		}
	}
}

func TestLimiterConcurrentChurnStaysWithinKeyBudget(t *testing.T) {
	const maxKeys = 40
	l := NewWithLimits(1000, 1000, time.Minute, maxKeys)
	now := time.Unix(1000, 0)
	var wg sync.WaitGroup
	for i := 0; i < 400; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			l.Allow(fmt.Sprintf("client-%d", i), now)
		}(i)
	}
	wg.Wait()
	if got := l.keyCount.Load(); got > maxKeys {
		t.Fatalf("resident key count=%d exceeds budget=%d", got, maxKeys)
	}
}
