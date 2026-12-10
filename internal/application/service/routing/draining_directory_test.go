package routing

import (
	"context"
	"testing"
)

type drainingDirectoryStub struct {
	targets []EngineTarget
}

type drainingProviderStub struct {
	engineIDs []string
	podNames  []string
}

func (d drainingDirectoryStub) ListReady(context.Context) ([]EngineTarget, error) {
	out := make([]EngineTarget, len(d.targets))
	copy(out, d.targets)
	return out, nil
}

func (d drainingProviderStub) DrainingSnapshot(context.Context) *DrainingTargets {
	return NewDrainingTargets(d.engineIDs, d.podNames)
}

func TestWithDrainingTargetsFiltersEngineIDs(t *testing.T) {
	directory := WithDrainingTargets(
		drainingDirectoryStub{
			targets: []EngineTarget{
				{EngineID: "engine-a", Addr: "engine-a:50052", PodName: "engine-a"},
				{EngineID: "engine-b", Addr: "engine-b:50052", PodName: "engine-b"},
			},
		},
		[]string{"engine-a"},
		nil,
	)

	targets, err := directory.ListReady(context.Background())
	if err != nil {
		t.Fatalf("ListReady() err=%v", err)
	}
	if len(targets) != 1 || targets[0].EngineID != "engine-b" {
		t.Fatalf("unexpected targets=%v", targets)
	}
}

func TestWithDrainingTargetsFiltersPodNames(t *testing.T) {
	directory := WithDrainingTargets(
		drainingDirectoryStub{
			targets: []EngineTarget{
				{EngineID: "engine-a", Addr: "engine-a:50052", PodName: "pod-a"},
				{EngineID: "engine-b", Addr: "engine-b:50052", PodName: "pod-b"},
			},
		},
		nil,
		[]string{"pod-b"},
	)

	targets, err := directory.ListReady(context.Background())
	if err != nil {
		t.Fatalf("ListReady() err=%v", err)
	}
	if len(targets) != 1 || targets[0].PodName != "pod-a" {
		t.Fatalf("unexpected targets=%v", targets)
	}
}

func TestWithDrainingTargetsFallsBackWhenAllTargetsAreDraining(t *testing.T) {
	directory := WithDrainingTargets(
		drainingDirectoryStub{
			targets: []EngineTarget{
				{EngineID: "engine-a", Addr: "engine-a:50052", PodName: "pod-a"},
			},
		},
		[]string{"engine-a"},
		nil,
	)

	targets, err := directory.ListReady(context.Background())
	if err != nil {
		t.Fatalf("ListReady() err=%v", err)
	}
	if len(targets) != 1 || targets[0].EngineID != "engine-a" {
		t.Fatalf("unexpected targets=%v", targets)
	}
}

func TestWithDynamicDrainingTargetsFiltersProviderTargets(t *testing.T) {
	directory := WithDynamicDrainingTargets(
		drainingDirectoryStub{
			targets: []EngineTarget{
				{EngineID: "engine-a", Addr: "engine-a:50052", PodName: "pod-a"},
				{EngineID: "engine-b", Addr: "engine-b:50052", PodName: "pod-b"},
			},
		},
		drainingProviderStub{engineIDs: []string{"engine-b"}},
	)

	targets, err := directory.ListReady(context.Background())
	if err != nil {
		t.Fatalf("ListReady() err=%v", err)
	}
	if len(targets) != 1 || targets[0].EngineID != "engine-a" {
		t.Fatalf("unexpected targets=%v", targets)
	}
}

type snapshotDirectoryStub struct {
	snapshot *EngineSnapshot
}

func (d *snapshotDirectoryStub) ListReady(context.Context) ([]EngineTarget, error) {
	return d.snapshot.Targets(), nil
}

func (d *snapshotDirectoryStub) ReadySnapshot(context.Context) (*EngineSnapshot, error) {
	return d.snapshot, nil
}

type drainSnapshotProviderStub struct {
	draining *DrainingTargets
}

func (p *drainSnapshotProviderStub) DrainingSnapshot(context.Context) *DrainingTargets {
	return p.draining
}

func TestDynamicDirectoryReusesImmutableSnapshotAndAppliesUpdates(t *testing.T) {
	targets := []EngineTarget{
		{EngineID: "engine-a", PodName: "Pod-A"},
		{EngineID: "engine-b", PodName: "Pod-B"},
	}
	source := &snapshotDirectoryStub{snapshot: NewEngineSnapshot(targets)}
	provider := &drainSnapshotProviderStub{draining: NewDrainingTargets(nil, []string{" pod-a "})}
	directory := WithDynamicDrainingTargets(source, provider)

	initial, err := ReadySnapshot(t.Context(), directory)
	if err != nil || initial.Len() != 1 || initial.Target(0).EngineID != "engine-b" {
		t.Fatalf("initial snapshot=%v err=%v", initial, err)
	}
	list, err := directory.ListReady(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	list[0].EngineID = "modified by caller"
	targets[0].EngineID = "modified after publication"
	cached, err := ReadySnapshot(t.Context(), directory)
	if err != nil || cached != initial || cached.Target(0).EngineID != "engine-b" {
		t.Fatalf("cached snapshot=%v err=%v", cached, err)
	}

	provider.draining = NewDrainingTargets([]string{"engine-b"}, nil)
	reconfigured, err := ReadySnapshot(t.Context(), directory)
	if err != nil || reconfigured == initial || reconfigured.Len() != 1 || reconfigured.Target(0).EngineID != "engine-a" {
		t.Fatalf("reconfigured snapshot=%v err=%v", reconfigured, err)
	}
	source.snapshot = NewEngineSnapshot([]EngineTarget{{EngineID: "engine-c"}})
	replaced, err := ReadySnapshot(t.Context(), directory)
	if err != nil || replaced.Len() != 1 || replaced.Target(0).EngineID != "engine-c" {
		t.Fatalf("replacement snapshot=%v err=%v", replaced, err)
	}
}
