package ratelimit

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultKeyTTL  = 5 * time.Minute
	defaultMaxKeys = 10_000
	shardCount     = 32
)

// Limiter is a process-local token bucket limiter. Keys are kept for a bounded
// period after their last use and the map has a hard cardinality limit.
type Limiter struct {
	rate       float64
	burst      float64
	ttl        time.Duration
	maxKeys    int64
	sweepEvery time.Duration
	shards     []bucketShard
	keyCount   atomic.Int64
	nextSweep  atomic.Int64

	// When the key map is full, unknown keys share this bounded overflow
	// bucket. This preserves a small amount of admission capacity without
	// allowing key churn to grow the map or reset an existing bucket.
	overflowMu sync.Mutex
	overflow   state
}

type bucketShard struct {
	mu      sync.Mutex
	buckets map[string]*state
}

type state struct {
	tokens   float64
	last     time.Time
	lastSeen time.Time
	set      bool
}

// New returns a limiter with the standard bounded key cache settings.
func New(ratePerSecond float64, burst int) *Limiter {
	return NewWithLimits(ratePerSecond, burst, defaultKeyTTL, defaultMaxKeys)
}

// NewWithLimits configures both the token bucket and its bounded key cache.
// maxKeys is the maximum number of per-key buckets; requests for additional
// keys share a single overflow bucket until inactive keys expire.
func NewWithLimits(ratePerSecond float64, burst int, keyTTL time.Duration, maxKeys int) *Limiter {
	if ratePerSecond <= 0 {
		ratePerSecond = 1
	}
	if burst <= 0 {
		burst = 1
	}
	if keyTTL <= 0 {
		keyTTL = defaultKeyTTL
	}
	if maxKeys <= 0 {
		maxKeys = defaultMaxKeys
	}

	n := shardCount
	if maxKeys < n {
		n = maxKeys
	}
	sweepEvery := keyTTL / 4
	if sweepEvery > 30*time.Second || sweepEvery <= 0 {
		sweepEvery = 30 * time.Second
	}

	l := &Limiter{
		rate:       ratePerSecond,
		burst:      float64(burst),
		ttl:        keyTTL,
		maxKeys:    int64(maxKeys),
		sweepEvery: sweepEvery,
		shards:     make([]bucketShard, n),
	}
	for i := range l.shards {
		l.shards[i].buckets = make(map[string]*state)
	}
	return l
}

func (l *Limiter) Allow(key string, now time.Time) bool {
	if l == nil {
		return true
	}
	l.sweepExpiredIfDue(now)

	shard := &l.shards[keyShard(key, len(l.shards))]
	shard.mu.Lock()
	if s, ok := shard.buckets[key]; ok {
		if expired(s.lastSeen, now, l.ttl) {
			delete(shard.buckets, key)
			l.keyCount.Add(-1)
		} else {
			s.lastSeen = now
			allowed := takeToken(s, l.rate, l.burst, now)
			shard.mu.Unlock()
			return allowed
		}
	}
	if l.reserveKey() {
		shard.buckets[key] = &state{tokens: l.burst - 1, last: now, lastSeen: now, set: true}
		shard.mu.Unlock()
		return true
	}
	shard.mu.Unlock()

	// A full map may contain inactive keys that hashed to other shards. Sweep
	// only on saturation, then retry once before using the shared overflow
	// budget. There is no background cleanup goroutine to outlive the limiter.
	l.sweepExpiredIfDue(now)

	shard.mu.Lock()
	if s, ok := shard.buckets[key]; ok {
		// A concurrent request may have inserted this key while the sweep ran.
		if expired(s.lastSeen, now, l.ttl) {
			delete(shard.buckets, key)
			l.keyCount.Add(-1)
		} else {
			s.lastSeen = now
			allowed := takeToken(s, l.rate, l.burst, now)
			shard.mu.Unlock()
			return allowed
		}
	}
	if l.reserveKey() {
		shard.buckets[key] = &state{tokens: l.burst - 1, last: now, lastSeen: now, set: true}
		shard.mu.Unlock()
		return true
	}
	shard.mu.Unlock()

	return l.allowOverflow(now)
}

func (l *Limiter) reserveKey() bool {
	for {
		current := l.keyCount.Load()
		if current >= l.maxKeys {
			return false
		}
		if l.keyCount.CompareAndSwap(current, current+1) {
			return true
		}
	}
}

func (l *Limiter) sweepShardLocked(shard *bucketShard, now time.Time) {
	for key, s := range shard.buckets {
		if expired(s.lastSeen, now, l.ttl) {
			delete(shard.buckets, key)
			l.keyCount.Add(-1)
		}
	}
}

func (l *Limiter) sweepExpiredIfDue(now time.Time) {
	nowUnix := now.UnixNano()
	for {
		next := l.nextSweep.Load()
		if nowUnix < next {
			return
		}
		if l.nextSweep.CompareAndSwap(next, now.Add(l.sweepEvery).UnixNano()) {
			break
		}
	}
	for i := range l.shards {
		shard := &l.shards[i]
		shard.mu.Lock()
		l.sweepShardLocked(shard, now)
		shard.mu.Unlock()
	}
}

func (l *Limiter) allowOverflow(now time.Time) bool {
	l.overflowMu.Lock()
	defer l.overflowMu.Unlock()
	if !l.overflow.set {
		l.overflow = state{tokens: l.burst - 1, last: now, lastSeen: now, set: true}
		return true
	}
	l.overflow.lastSeen = now
	return takeToken(&l.overflow, l.rate, l.burst, now)
}

func expired(lastSeen, now time.Time, ttl time.Duration) bool {
	return !now.Before(lastSeen) && now.Sub(lastSeen) >= ttl
}

func takeToken(s *state, rate, burst float64, now time.Time) bool {
	elapsed := now.Sub(s.last).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}
	s.tokens += elapsed * rate
	if s.tokens > burst {
		s.tokens = burst
	}
	s.last = now

	if s.tokens < 1 {
		return false
	}
	s.tokens--
	return true
}

func keyShard(key string, count int) int {
	h := uint32(2166136261)
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return int(h % uint32(count))
}
