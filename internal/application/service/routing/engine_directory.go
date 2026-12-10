package routing

import (
	"context"
	"slices"
)

type EngineTarget struct {
	EngineID string
	Addr     string
	PodName  string
	Zone     string
}

type EngineDirectory interface {
	ListReady(ctx context.Context) ([]EngineTarget, error)
}

// EngineSnapshot holds an immutable set of ready targets in directory order.
type EngineSnapshot struct {
	targets []EngineTarget
	names   []routingNames
}

type routingNames struct {
	engineID string
	podName  string
}

// NewEngineSnapshot prepares a snapshot for routing and drain filtering.
func NewEngineSnapshot(targets []EngineTarget) *EngineSnapshot {
	snapshot := &EngineSnapshot{
		targets: append([]EngineTarget(nil), targets...),
		names:   make([]routingNames, len(targets)),
	}
	for i, target := range targets {
		snapshot.names[i] = routingNames{
			engineID: normalizeRoutingValue(target.EngineID),
			podName:  normalizeRoutingValue(target.PodName),
		}
	}
	return snapshot
}

func (s *EngineSnapshot) Len() int { return len(s.targets) }

func (s *EngineSnapshot) Target(index int) EngineTarget { return s.targets[index] }

func (s *EngineSnapshot) Matches(targets []EngineTarget) bool {
	return slices.Equal(s.targets, targets)
}

// Targets returns a copy for callers of EngineDirectory.ListReady.
func (s *EngineSnapshot) Targets() []EngineTarget {
	return append(make([]EngineTarget, 0, s.Len()), s.targets...)
}

// ReadySnapshot reuses discovery's snapshot when the directory supports it.
func ReadySnapshot(ctx context.Context, directory EngineDirectory) (*EngineSnapshot, error) {
	if snapshots, ok := directory.(interface {
		ReadySnapshot(context.Context) (*EngineSnapshot, error)
	}); ok {
		return snapshots.ReadySnapshot(ctx)
	}
	targets, err := directory.ListReady(ctx)
	if err != nil {
		return nil, err
	}
	return NewEngineSnapshot(targets), nil
}
