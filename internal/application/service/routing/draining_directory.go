package routing

import (
	"context"
	"strings"
	"sync"
)

// DrainingTargets contains immutable, normalized membership sets for routing.
type DrainingTargets struct {
	engineIDs map[string]struct{}
	podNames  map[string]struct{}
}

func NewDrainingTargets(engineIDs, podNames []string) *DrainingTargets {
	return &DrainingTargets{
		engineIDs: normalizeRoutingSet(engineIDs),
		podNames:  normalizeRoutingSet(podNames),
	}
}

type DrainingTargetsProvider interface {
	DrainingSnapshot(ctx context.Context) *DrainingTargets
}

type drainingDirectory struct {
	inner    EngineDirectory
	static   *DrainingTargets
	provider DrainingTargetsProvider

	mu           sync.Mutex
	lastSource   *EngineSnapshot
	lastDraining *DrainingTargets
	lastFiltered *EngineSnapshot
}

func WithDrainingTargets(inner EngineDirectory, engineIDs, podNames []string) EngineDirectory {
	draining := NewDrainingTargets(engineIDs, podNames)
	if inner == nil || draining.empty() {
		return inner
	}
	return &drainingDirectory{inner: inner, static: draining}
}

func WithDynamicDrainingTargets(inner EngineDirectory, provider DrainingTargetsProvider) EngineDirectory {
	if inner == nil || provider == nil {
		return inner
	}
	return &drainingDirectory{inner: inner, provider: provider}
}

func (d *drainingDirectory) ListReady(ctx context.Context) ([]EngineTarget, error) {
	snapshot, err := d.ReadySnapshot(ctx)
	if err != nil {
		return nil, err
	}
	return snapshot.Targets(), nil
}

func (d *drainingDirectory) ReadySnapshot(ctx context.Context) (*EngineSnapshot, error) {
	source, err := ReadySnapshot(ctx, d.inner)
	if err != nil || source.Len() == 0 {
		return source, err
	}

	draining := d.static
	if d.provider != nil {
		draining = d.provider.DrainingSnapshot(ctx)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if source != d.lastSource || draining != d.lastDraining {
		d.lastSource = source
		d.lastDraining = draining
		d.lastFiltered = source.withoutDraining(draining)
	}
	return d.lastFiltered, nil
}

func (s *EngineSnapshot) withoutDraining(draining *DrainingTargets) *EngineSnapshot {
	if draining.empty() {
		return s
	}
	var filtered *EngineSnapshot
	for i, names := range s.names {
		_, drainingEngine := draining.engineIDs[names.engineID]
		_, drainingPod := draining.podNames[names.podName]
		if drainingEngine || drainingPod {
			if filtered == nil {
				filtered = &EngineSnapshot{
					targets: append(make([]EngineTarget, 0, s.Len()-1), s.targets[:i]...),
					names:   append(make([]routingNames, 0, s.Len()-1), s.names[:i]...),
				}
			}
		} else if filtered != nil {
			filtered.targets = append(filtered.targets, s.targets[i])
			filtered.names = append(filtered.names, names)
		}
	}
	if filtered == nil || filtered.Len() == 0 {
		return s
	}
	return filtered
}

func (d *DrainingTargets) empty() bool {
	return d == nil || (len(d.engineIDs) == 0 && len(d.podNames) == 0)
}

func normalizeRoutingSet(values []string) map[string]struct{} {
	if len(values) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		if normalized := normalizeRoutingValue(value); normalized != "" {
			set[normalized] = struct{}{}
		}
	}
	return set
}

func normalizeRoutingValue(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
