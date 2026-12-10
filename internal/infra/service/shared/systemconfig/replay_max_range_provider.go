package systemconfig

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

const replayMaxRangeSecondsKey = "replay.max_range_seconds"

type ReplayMaxRangeProvider struct {
	client   systempb.VmsDatabaseSystemServiceClient
	ttl      time.Duration
	fallback time.Duration
	now      func() time.Time

	mu    sync.Mutex
	cache replayMaxRangeCache
}

type replayMaxRangeCache struct {
	expiresAt time.Time
	value     time.Duration
	ok        bool
}

func NewReplayMaxRangeProvider(client systempb.VmsDatabaseSystemServiceClient, ttl time.Duration, fallback time.Duration) *ReplayMaxRangeProvider {
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	if fallback <= 0 {
		fallback = time.Hour
	}
	return &ReplayMaxRangeProvider{
		client:   client,
		ttl:      ttl,
		fallback: fallback,
	}
}

func (p *ReplayMaxRangeProvider) MaxReplayRange(ctx context.Context, rctx requestcontext.RequestContext) time.Duration {
	if p == nil {
		return time.Hour
	}
	now := time.Now
	if p.now != nil {
		now = p.now
	}

	t := now()

	p.mu.Lock()
	entry := p.cache
	if entry.ok && t.Before(entry.expiresAt) {
		p.mu.Unlock()
		return entry.value
	}
	p.mu.Unlock()

	val := p.fetch(ctx, rctx)

	p.mu.Lock()
	p.cache = replayMaxRangeCache{ok: true, value: val, expiresAt: t.Add(p.ttl)}
	p.mu.Unlock()

	return val
}

func (p *ReplayMaxRangeProvider) fetch(ctx context.Context, rctx requestcontext.RequestContext) time.Duration {
	if p.client == nil {
		return p.fallback
	}

	resp, err := p.client.GetSystemConfigValue(ctx, &systempb.GetSystemConfigValueRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Key:     replayMaxRangeSecondsKey,
	})
	if err != nil || resp == nil {
		return p.fallback
	}

	raw := strings.TrimSpace(resp.GetValue())
	secs, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || secs <= 0 {
		return p.fallback
	}

	maxSeconds := int64(math.MaxInt64) / int64(time.Second)
	if secs > maxSeconds {
		return p.fallback
	}

	d := time.Duration(secs) * time.Second
	if d <= 0 {
		return p.fallback
	}
	return d
}
