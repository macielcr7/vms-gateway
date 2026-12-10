package systemconfig

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

const (
	engineDrainingEngineIDsKey = "engine.rebalance.draining_engine_ids"
	engineDrainingPodNamesKey  = "engine.rebalance.draining_pod_names"
	drainRefreshTimeout        = 3 * time.Second
	drainRefreshRetryDelay     = 5 * time.Second
	maxDrainConfigBytes        = 64 * 1024
	maxDrainTargets            = 1024
	maxDrainTargetBytes        = 256
)

type EngineDrainProvider struct {
	client            systempb.VmsDatabaseSystemServiceClient
	ttl               time.Duration
	refreshTimeout    time.Duration
	fallbackEngineIDs []string
	fallbackPodNames  []string
	fallbackDraining  *routingservice.DrainingTargets
	now               func() time.Time

	mu      sync.Mutex
	cache   engineDrainCache
	refresh *engineDrainRefresh
}

type engineDrainCache struct {
	engineIDs   []string
	podNames    []string
	draining    *routingservice.DrainingTargets
	expiresAt   time.Time
	lastSuccess time.Time
	lastError   string
	hasSnapshot bool
}

type engineDrainRefresh struct {
	done chan struct{}
}

type EngineDrainStatus struct {
	Healthy       bool
	Age           time.Duration
	LastSuccessAt time.Time
	LastError     string
}

func NewEngineDrainProvider(client systempb.VmsDatabaseSystemServiceClient, ttl time.Duration, fallbackEngineIDs []string, fallbackPodNames []string) *EngineDrainProvider {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	fallbackEngineIDs = normalizeRoutingList(fallbackEngineIDs)
	fallbackPodNames = normalizeRoutingList(fallbackPodNames)
	return &EngineDrainProvider{
		client:            client,
		ttl:               ttl,
		refreshTimeout:    drainRefreshTimeout,
		fallbackEngineIDs: fallbackEngineIDs,
		fallbackPodNames:  fallbackPodNames,
		fallbackDraining:  routingservice.NewDrainingTargets(fallbackEngineIDs, fallbackPodNames),
		now:               time.Now,
	}
}

func (p *EngineDrainProvider) DrainingTargets(ctx context.Context) ([]string, []string) {
	snapshot := p.load(ctx)
	return append([]string(nil), snapshot.engineIDs...), append([]string(nil), snapshot.podNames...)
}

// DrainingSnapshot reuses the membership sets built at the last refresh.
func (p *EngineDrainProvider) DrainingSnapshot(ctx context.Context) *routingservice.DrainingTargets {
	return p.load(ctx).draining
}

func (p *EngineDrainProvider) load(ctx context.Context) engineDrainCache {
	if p == nil {
		return engineDrainCache{}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	for {
		current := p.currentTime()
		p.mu.Lock()
		if p.client == nil {
			if !p.cache.hasSnapshot {
				p.cache = engineDrainCache{
					engineIDs:   p.fallbackEngineIDs,
					podNames:    p.fallbackPodNames,
					draining:    p.fallbackDraining,
					expiresAt:   current.Add(p.ttl),
					lastSuccess: current,
					hasSnapshot: true,
				}
			}
			snapshot := p.snapshotLocked()
			p.mu.Unlock()
			return snapshot
		}

		if p.cache.hasSnapshot && current.Before(p.cache.expiresAt) {
			snapshot := p.snapshotLocked()
			p.mu.Unlock()
			return snapshot
		}
		if !p.cache.hasSnapshot && !p.cache.expiresAt.IsZero() && current.Before(p.cache.expiresAt) {
			snapshot := p.snapshotLocked()
			p.mu.Unlock()
			return snapshot
		}

		if p.refresh != nil {
			refresh := p.refresh
			if p.cache.hasSnapshot {
				snapshot := p.snapshotLocked()
				p.mu.Unlock()
				return snapshot
			}
			p.mu.Unlock()
			select {
			case <-ctx.Done():
				return p.fallbackSnapshot()
			case <-refresh.done:
				continue
			}
		}

		refresh := &engineDrainRefresh{done: make(chan struct{})}
		p.refresh = refresh
		refreshBase := context.WithoutCancel(ctx)
		refreshCtx, cancel := context.WithTimeout(refreshBase, p.refreshTimeout)
		stale := p.snapshotLocked()
		hasSnapshot := p.cache.hasSnapshot
		p.mu.Unlock()

		go p.runRefresh(refreshCtx, cancel, refresh)
		if hasSnapshot {
			return stale
		}
		select {
		case <-ctx.Done():
			return p.fallbackSnapshot()
		case <-refresh.done:
			continue
		}
	}
}

func (p *EngineDrainProvider) Status() EngineDrainStatus {
	if p == nil {
		return EngineDrainStatus{}
	}
	p.mu.Lock()
	status := EngineDrainStatus{
		Healthy:       p.cache.hasSnapshot && p.cache.lastError == "",
		LastSuccessAt: p.cache.lastSuccess,
		LastError:     p.cache.lastError,
	}
	p.mu.Unlock()
	if !status.LastSuccessAt.IsZero() {
		status.Age = p.currentTime().Sub(status.LastSuccessAt)
		if status.Age < 0 {
			status.Age = 0
		}
	}
	return status
}

func (p *EngineDrainProvider) runRefresh(ctx context.Context, cancel context.CancelFunc, refresh *engineDrainRefresh) {
	defer cancel()
	engineIDs, podNames, err := p.fetch(ctx)
	completed := p.currentTime()

	p.mu.Lock()
	if p.refresh == refresh {
		if err == nil {
			p.cache = engineDrainCache{
				engineIDs:   engineIDs,
				podNames:    podNames,
				draining:    routingservice.NewDrainingTargets(engineIDs, podNames),
				expiresAt:   completed.Add(p.ttl),
				lastSuccess: completed,
				hasSnapshot: true,
			}
		} else {
			p.cache.lastError = err.Error()
			p.cache.expiresAt = completed.Add(p.refreshRetryDelay())
		}
		p.refresh = nil
	}
	close(refresh.done)
	p.mu.Unlock()
}

func (p *EngineDrainProvider) fetch(ctx context.Context) ([]string, []string, error) {
	if p.client == nil {
		return append([]string(nil), p.fallbackEngineIDs...), append([]string(nil), p.fallbackPodNames...), nil
	}
	rctx := requestcontext.RequestContext{SourceService: "vms-gateway"}
	engineResp, err := p.client.GetSystemConfigValue(ctx, &systempb.GetSystemConfigValueRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Key:     engineDrainingEngineIDsKey,
	})
	if err != nil {
		return nil, nil, err
	}
	if engineResp == nil {
		return nil, nil, errors.New("empty engine draining configuration response")
	}
	podResp, err := p.client.GetSystemConfigValue(ctx, &systempb.GetSystemConfigValueRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Key:     engineDrainingPodNamesKey,
	})
	if err != nil {
		return nil, nil, err
	}
	if podResp == nil {
		return nil, nil, errors.New("empty pod draining configuration response")
	}
	dynamicEngineIDs, err := parseRoutingCSV(engineResp.GetValue())
	if err != nil {
		return nil, nil, err
	}
	dynamicPodNames, err := parseRoutingCSV(podResp.GetValue())
	if err != nil {
		return nil, nil, err
	}
	engineIDs := mergeRoutingLists(p.fallbackEngineIDs, dynamicEngineIDs)
	podNames := mergeRoutingLists(p.fallbackPodNames, dynamicPodNames)
	return engineIDs, podNames, nil
}

func (p *EngineDrainProvider) snapshotLocked() engineDrainCache {
	if p.cache.hasSnapshot {
		return p.cache
	}
	return engineDrainCache{
		engineIDs: p.fallbackEngineIDs,
		podNames:  p.fallbackPodNames,
		draining:  p.fallbackDraining,
	}
}

func (p *EngineDrainProvider) fallbackSnapshot() engineDrainCache {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotLocked()
}

func (p *EngineDrainProvider) refreshRetryDelay() time.Duration {
	if p.ttl < drainRefreshRetryDelay {
		return p.ttl
	}
	return drainRefreshRetryDelay
}

func (p *EngineDrainProvider) currentTime() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

func parseRoutingCSV(value string) ([]string, error) {
	if len(value) > maxDrainConfigBytes {
		return nil, errors.New("draining configuration exceeds byte limit")
	}
	parts := splitCSV(value)
	if len(parts) > maxDrainTargets {
		return nil, errors.New("draining configuration exceeds target limit")
	}
	for _, part := range parts {
		if len(strings.TrimSpace(part)) > maxDrainTargetBytes {
			return nil, errors.New("draining configuration target exceeds length limit")
		}
	}
	return normalizeRoutingList(parts), nil
}

func normalizeRoutingList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		normalized := strings.ToLower(strings.TrimSpace(value))
		if normalized == "" || len(normalized) > maxDrainTargetBytes {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
		if len(out) >= maxDrainTargets {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func mergeRoutingLists(base []string, overlay []string) []string {
	if len(base) == 0 {
		return append([]string(nil), overlay...)
	}
	if len(overlay) == 0 {
		return append([]string(nil), base...)
	}
	out := append([]string(nil), base...)
	seen := make(map[string]struct{}, len(base)+len(overlay))
	for _, value := range out {
		seen[value] = struct{}{}
	}
	for _, value := range overlay {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
		if len(out) >= maxDrainTargets {
			break
		}
	}
	return out
}

func splitCSV(value string) []string {
	out := make([]string, 0)
	start := 0
	for i := 0; i <= len(value); i++ {
		if i < len(value) && value[i] != ',' {
			continue
		}
		out = append(out, value[start:i])
		start = i + 1
	}
	return out
}

var _ routingservice.DrainingTargetsProvider = (*EngineDrainProvider)(nil)
