package system

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	leaseentity "github.com/macielcr7/vms-gateway/internal/domain/entity/lease/dvr_engine_lease"
)

type fakeEngineDirectory struct {
	targets []routingservice.EngineTarget
	err     error
}

func (f fakeEngineDirectory) ListReady(context.Context) ([]routingservice.EngineTarget, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]routingservice.EngineTarget(nil), f.targets...), nil
}

type fakeLeaseRepo struct {
	counts []leaseentity.OwnerCount
	err    error
}

func (f fakeLeaseRepo) GetDvrLease(context.Context, requestcontext.RequestContext, uint64) (leaseentity.Lease, error) {
	return leaseentity.Lease{}, nil
}

func (f fakeLeaseRepo) CountActiveDvrLeasesByOwner(context.Context, requestcontext.RequestContext) ([]leaseentity.OwnerCount, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]leaseentity.OwnerCount(nil), f.counts...), nil
}

func TestEngineRoutingDrainStatus_UnavailableWhenDependenciesMissing(t *testing.T) {
	uc := Usecase{Configs: &fakeConfigRepo{}}
	_, err := uc.GetEngineRoutingDrainStatus(context.Background(), requestcontext.RequestContext{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestEngineRoutingDrainStatus_ComputesEvacuationAndRecommendation(t *testing.T) {
	uc := Usecase{
		Configs: &fakeConfigRepo{
			values: map[string]string{
				engineRebalanceDrainingEngineIDsKey:     "engine-b",
				engineRebalanceDrainingPodNamesKey:      "",
				engineRebalanceEvacuationEngineIDKey:    "engine-b",
				engineRebalanceEvacuationRequestedByKey: "user:42",
			},
		},
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 5},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 0},
				{OwnerEngineID: "engine-z", ActiveDvrCount: 2},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a", Addr: "engine-a:50052", Zone: "a"},
				{EngineID: "engine-b", PodName: "pod-b", Addr: "engine-b:50052", Zone: "b"},
			},
		},
	}

	got, err := uc.GetEngineRoutingDrainStatus(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("GetEngineRoutingDrainStatus error: %v", err)
	}
	if got.ReadyEngines != 2 {
		t.Fatalf("ReadyEngines=%d", got.ReadyEngines)
	}
	if got.TotalActiveDvrLeases != 7 {
		t.Fatalf("TotalActiveDvrLeases=%d", got.TotalActiveDvrLeases)
	}
	if got.OrphanActiveDvrLeases != 2 {
		t.Fatalf("OrphanActiveDvrLeases=%d", got.OrphanActiveDvrLeases)
	}
	if !got.DrainInProgress {
		t.Fatalf("expected DrainInProgress=true")
	}
	if len(got.EvacuatedEngineIDs) != 1 || got.EvacuatedEngineIDs[0] != "engine-b" {
		t.Fatalf("EvacuatedEngineIDs=%v", got.EvacuatedEngineIDs)
	}
	if got.RecommendedDrainEngineID != "" {
		t.Fatalf("expected no recommendation during active drain, got %q", got.RecommendedDrainEngineID)
	}
	if len(got.Engines) != 2 {
		t.Fatalf("Engines=%d", len(got.Engines))
	}
	if got.Engines[0].EngineID != "engine-a" || got.Engines[0].ActiveDvrLeases != 5 {
		t.Fatalf("unexpected first engine: %+v", got.Engines[0])
	}
	if !got.Engines[1].Draining || !got.Engines[1].SafeToStop {
		t.Fatalf("unexpected second engine: %+v", got.Engines[1])
	}
	if got.ActiveEvacuation == nil {
		t.Fatalf("expected ActiveEvacuation")
	}
	if !got.ActiveEvacuation.TargetReady || !got.ActiveEvacuation.TargetSafeToStop {
		t.Fatalf("unexpected ActiveEvacuation=%+v", got.ActiveEvacuation)
	}
	if got.ActiveEvacuation.ReadyForStop {
		t.Fatalf("expected ReadyForStop=false")
	}
	if got.ActiveEvacuation.OwnershipStabilized {
		t.Fatalf("expected OwnershipStabilized=false")
	}
	if got.ActiveEvacuation.StopAllowed {
		t.Fatalf("expected StopAllowed=false")
	}
	if !got.ActiveEvacuation.AbortAllowed {
		t.Fatalf("expected AbortAllowed=true")
	}
	if got.ActiveEvacuation.FinishAllowed {
		t.Fatalf("expected FinishAllowed=false")
	}
	if got.ActiveEvacuation.NextAction != "mark_ready_for_stop" {
		t.Fatalf("NextAction=%q", got.ActiveEvacuation.NextAction)
	}
	if len(got.ActiveEvacuation.BlockingReasons) != 1 || got.ActiveEvacuation.BlockingReasons[0] != "ready_for_stop_missing" {
		t.Fatalf("BlockingReasons=%v", got.ActiveEvacuation.BlockingReasons)
	}
}

func TestEngineRoutingDrainStatus_RecommendsHottestEngineWhenNoDrainRunning(t *testing.T) {
	uc := Usecase{
		Configs: &fakeConfigRepo{
			values: map[string]string{
				engineRebalanceDrainingEngineIDsKey: "",
				engineRebalanceDrainingPodNamesKey:  "",
			},
		},
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 7},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 2},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	got, err := uc.GetEngineRoutingDrainStatus(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("GetEngineRoutingDrainStatus error: %v", err)
	}
	if got.RecommendedDrainEngineID != "engine-a" {
		t.Fatalf("RecommendedDrainEngineID=%q", got.RecommendedDrainEngineID)
	}
	if got.RecommendedDrainPodName != "pod-a" {
		t.Fatalf("RecommendedDrainPodName=%q", got.RecommendedDrainPodName)
	}
}

func TestStartEngineRoutingEvacuation_UsesRecommendationWhenInputEmpty(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey: "",
			engineRebalanceDrainingPodNamesKey:  "",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 7},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 2},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	got, err := uc.StartEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, StartEngineRoutingEvacuationInput{})
	if err != nil {
		t.Fatalf("StartEngineRoutingEvacuation error: %v", err)
	}
	if !got.DrainInProgress {
		t.Fatalf("expected DrainInProgress=true")
	}
	if len(got.DrainingEngineIDs) != 1 || got.DrainingEngineIDs[0] != "engine-a" {
		t.Fatalf("DrainingEngineIDs=%v", got.DrainingEngineIDs)
	}
	if len(got.DrainingPodNames) != 1 || got.DrainingPodNames[0] != "pod-a" {
		t.Fatalf("DrainingPodNames=%v", got.DrainingPodNames)
	}
	if got.ActiveEvacuation == nil {
		t.Fatalf("expected ActiveEvacuation")
	}
	if got.ActiveEvacuation.EngineID != "engine-a" || got.ActiveEvacuation.PodName != "pod-a" {
		t.Fatalf("ActiveEvacuation=%+v", got.ActiveEvacuation)
	}
	if got.ActiveEvacuation.RequestedBy != "unknown" {
		t.Fatalf("RequestedBy=%q", got.ActiveEvacuation.RequestedBy)
	}
	if repo.values[engineRebalanceEvacuationEngineIDKey] != "engine-a" {
		t.Fatalf("stored evacuation engine=%q", repo.values[engineRebalanceEvacuationEngineIDKey])
	}
}

func TestStartEngineRoutingEvacuation_NotFoundWhenTargetMissing(t *testing.T) {
	uc := Usecase{
		Configs: &fakeConfigRepo{values: map[string]string{}},
		Leases:  fakeLeaseRepo{},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
			},
		},
	}

	_, err := uc.StartEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, StartEngineRoutingEvacuationInput{
		EngineID: "engine-x",
	})
	if err != interfaces.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestFinishEngineRoutingEvacuation_RemovesSingleSafeCandidate(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:        "engine-b",
			engineRebalanceDrainingPodNamesKey:         "pod-b",
			engineRebalanceEvacuationEngineIDKey:       "engine-b",
			engineRebalanceEvacuationPodNameKey:        "pod-b",
			engineRebalanceEvacuationRequestedByKey:    "user:9",
			engineRebalanceEvacuationReadyForStopAtKey: "2026-03-12T10:00:00Z",
			engineRebalanceEvacuationReadyForStopByKey: "user:9",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 0},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
			},
		},
	}

	got, err := uc.FinishEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, FinishEngineRoutingEvacuationInput{})
	if err != nil {
		t.Fatalf("FinishEngineRoutingEvacuation error: %v", err)
	}
	if got.DrainInProgress {
		t.Fatalf("expected DrainInProgress=false")
	}
	if len(got.DrainingEngineIDs) != 0 {
		t.Fatalf("DrainingEngineIDs=%v", got.DrainingEngineIDs)
	}
	if len(got.DrainingPodNames) != 0 {
		t.Fatalf("DrainingPodNames=%v", got.DrainingPodNames)
	}
	if repo.values[engineRebalanceDrainingEngineIDsKey] != "" {
		t.Fatalf("stored engine ids=%q", repo.values[engineRebalanceDrainingEngineIDsKey])
	}
	if repo.values[engineRebalanceDrainingPodNamesKey] != "" {
		t.Fatalf("stored pod names=%q", repo.values[engineRebalanceDrainingPodNamesKey])
	}
	if repo.values[engineRebalanceEvacuationEngineIDKey] != "" {
		t.Fatalf("stored evacuation engine=%q", repo.values[engineRebalanceEvacuationEngineIDKey])
	}
	if repo.values[engineRebalanceEvacuationReadyForStopAtKey] != "" {
		t.Fatalf("stored ready_for_stop_at=%q", repo.values[engineRebalanceEvacuationReadyForStopAtKey])
	}
	if repo.values[engineRebalanceLastCompletedEngineIDKey] != "engine-b" {
		t.Fatalf("stored last completed engine=%q", repo.values[engineRebalanceLastCompletedEngineIDKey])
	}
	if repo.values[engineRebalanceLastCompletedPodNameKey] != "pod-b" {
		t.Fatalf("stored last completed pod=%q", repo.values[engineRebalanceLastCompletedPodNameKey])
	}
	if repo.values[engineRebalanceLastCompletedByKey] != "user:9" {
		t.Fatalf("stored last completed by=%q", repo.values[engineRebalanceLastCompletedByKey])
	}
	if got.ActiveEvacuation != nil {
		t.Fatalf("expected ActiveEvacuation=nil, got %+v", got.ActiveEvacuation)
	}
	if got.LastCompletedEvacuation == nil {
		t.Fatalf("expected LastCompletedEvacuation")
	}
	if got.LastCompletedEvacuation.EngineID != "engine-b" || got.LastCompletedEvacuation.PodName != "pod-b" {
		t.Fatalf("LastCompletedEvacuation=%+v", got.LastCompletedEvacuation)
	}
	if got.LastCompletedEvacuation.CompletedAt == nil {
		t.Fatalf("expected CompletedAt")
	}
}

func TestFinishEngineRoutingEvacuation_RejectsUnsafeTarget(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey: "engine-b",
			engineRebalanceDrainingPodNamesKey:  "pod-b",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 1},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	_, err := uc.FinishEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, FinishEngineRoutingEvacuationInput{
		EngineID: "engine-b",
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestFinishEngineRoutingEvacuation_RejectsSafeTargetWithoutReadyForStop(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:     "engine-b",
			engineRebalanceDrainingPodNamesKey:      "pod-b",
			engineRebalanceEvacuationEngineIDKey:    "engine-b",
			engineRebalanceEvacuationPodNameKey:     "pod-b",
			engineRebalanceEvacuationRequestedByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 0},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	_, err := uc.FinishEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, FinishEngineRoutingEvacuationInput{
		EngineID: "engine-b",
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestFinishEngineRoutingEvacuation_RejectsReadyTargetEvenWhenReadyForStop(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:        "engine-b",
			engineRebalanceDrainingPodNamesKey:         "pod-b",
			engineRebalanceEvacuationEngineIDKey:       "engine-b",
			engineRebalanceEvacuationPodNameKey:        "pod-b",
			engineRebalanceEvacuationRequestedByKey:    "user:7",
			engineRebalanceEvacuationReadyForStopAtKey: "2026-03-12T10:00:00Z",
			engineRebalanceEvacuationReadyForStopByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 0},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	_, err := uc.FinishEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, FinishEngineRoutingEvacuationInput{})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestAbortEngineRoutingEvacuation_ClearsActiveReadyTarget(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:     "engine-b",
			engineRebalanceDrainingPodNamesKey:      "pod-b",
			engineRebalanceEvacuationEngineIDKey:    "engine-b",
			engineRebalanceEvacuationPodNameKey:     "pod-b",
			engineRebalanceEvacuationRequestedByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 1},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	got, err := uc.AbortEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, AbortEngineRoutingEvacuationInput{})
	if err != nil {
		t.Fatalf("AbortEngineRoutingEvacuation error: %v", err)
	}
	if got.DrainInProgress {
		t.Fatalf("expected DrainInProgress=false")
	}
	if got.ActiveEvacuation != nil {
		t.Fatalf("expected ActiveEvacuation=nil, got %+v", got.ActiveEvacuation)
	}
	if repo.values[engineRebalanceDrainingEngineIDsKey] != "" {
		t.Fatalf("stored engine ids=%q", repo.values[engineRebalanceDrainingEngineIDsKey])
	}
	if repo.values[engineRebalanceEvacuationEngineIDKey] != "" {
		t.Fatalf("stored evacuation engine=%q", repo.values[engineRebalanceEvacuationEngineIDKey])
	}
}

func TestAbortEngineRoutingEvacuation_RejectsMissingTargetFromReadySet(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:        "engine-b",
			engineRebalanceDrainingPodNamesKey:         "pod-b",
			engineRebalanceEvacuationEngineIDKey:       "engine-b",
			engineRebalanceEvacuationPodNameKey:        "pod-b",
			engineRebalanceEvacuationRequestedByKey:    "user:7",
			engineRebalanceEvacuationReadyForStopAtKey: "2026-03-12T10:00:00Z",
			engineRebalanceEvacuationReadyForStopByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
			},
		},
	}

	_, err := uc.AbortEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, AbortEngineRoutingEvacuationInput{})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestAdvanceEngineRoutingEvacuation_ExecutesReadyForStop(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:     "engine-b",
			engineRebalanceDrainingPodNamesKey:      "pod-b",
			engineRebalanceEvacuationEngineIDKey:    "engine-b",
			engineRebalanceEvacuationPodNameKey:     "pod-b",
			engineRebalanceEvacuationRequestedByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 0},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	got, err := uc.AdvanceEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{
		UserID: 11,
	}, AdvanceEngineRoutingEvacuationInput{})
	if err != nil {
		t.Fatalf("AdvanceEngineRoutingEvacuation error: %v", err)
	}
	if got.ExecutedAction != "mark_ready_for_stop" {
		t.Fatalf("ExecutedAction=%q", got.ExecutedAction)
	}
	if got.Status.ActiveEvacuation == nil || !got.Status.ActiveEvacuation.ReadyForStop {
		t.Fatalf("expected ActiveEvacuation ready_for_stop, got %+v", got.Status.ActiveEvacuation)
	}
	if got.Status.ActiveEvacuation.NextAction != "stop_target" {
		t.Fatalf("NextAction=%q", got.Status.ActiveEvacuation.NextAction)
	}
}

func TestAdvanceEngineRoutingEvacuation_NoopsWhenExternalStopIsRequired(t *testing.T) {
	uc := Usecase{
		Configs: &fakeConfigRepo{
			values: map[string]string{
				engineRebalanceDrainingEngineIDsKey:        "engine-b",
				engineRebalanceDrainingPodNamesKey:         "pod-b",
				engineRebalanceEvacuationEngineIDKey:       "engine-b",
				engineRebalanceEvacuationPodNameKey:        "pod-b",
				engineRebalanceEvacuationRequestedByKey:    "user:42",
				engineRebalanceEvacuationReadyForStopAtKey: "2026-03-12T10:00:00Z",
				engineRebalanceEvacuationReadyForStopByKey: "user:42",
			},
		},
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 5},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 0},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a", Addr: "engine-a:50052", Zone: "a"},
				{EngineID: "engine-b", PodName: "pod-b", Addr: "engine-b:50052", Zone: "b"},
			},
		},
	}

	got, err := uc.AdvanceEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, AdvanceEngineRoutingEvacuationInput{})
	if err != nil {
		t.Fatalf("AdvanceEngineRoutingEvacuation error: %v", err)
	}
	if got.ExecutedAction != "noop" {
		t.Fatalf("ExecutedAction=%q", got.ExecutedAction)
	}
	if got.Status.ActiveEvacuation == nil {
		t.Fatalf("expected ActiveEvacuation")
	}
	if got.Status.ActiveEvacuation.NextAction != "stop_target" {
		t.Fatalf("NextAction=%q", got.Status.ActiveEvacuation.NextAction)
	}
}

func TestStartEngineRoutingEvacuation_RejectsDifferentActiveEvacuation(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:     "engine-a",
			engineRebalanceDrainingPodNamesKey:      "pod-a",
			engineRebalanceEvacuationEngineIDKey:    "engine-a",
			engineRebalanceEvacuationPodNameKey:     "pod-a",
			engineRebalanceEvacuationRequestedByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 1},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 3},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	_, err := uc.StartEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, StartEngineRoutingEvacuationInput{
		EngineID: "engine-b",
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestMarkEngineRoutingEvacuationReadyForStop_MarksSafeTarget(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:     "engine-b",
			engineRebalanceDrainingPodNamesKey:      "pod-b",
			engineRebalanceEvacuationEngineIDKey:    "engine-b",
			engineRebalanceEvacuationPodNameKey:     "pod-b",
			engineRebalanceEvacuationRequestedByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 0},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	got, err := uc.MarkEngineRoutingEvacuationReadyForStop(context.Background(), requestcontext.RequestContext{
		UserID: 11,
	}, MarkEngineRoutingEvacuationReadyForStopInput{})
	if err != nil {
		t.Fatalf("MarkEngineRoutingEvacuationReadyForStop error: %v", err)
	}
	if got.ActiveEvacuation == nil || !got.ActiveEvacuation.ReadyForStop {
		t.Fatalf("expected ActiveEvacuation ready_for_stop, got %+v", got.ActiveEvacuation)
	}
	if got.ActiveEvacuation.ReadyForStopAt == nil {
		t.Fatalf("expected ReadyForStopAt")
	}
	if got.ActiveEvacuation.ReadyForStopBy != "user:11" {
		t.Fatalf("ReadyForStopBy=%q", got.ActiveEvacuation.ReadyForStopBy)
	}
	if !got.ActiveEvacuation.StopAllowed {
		t.Fatalf("expected StopAllowed=true")
	}
	if !got.ActiveEvacuation.AbortAllowed {
		t.Fatalf("expected AbortAllowed=true")
	}
	if got.ActiveEvacuation.FinishAllowed {
		t.Fatalf("expected FinishAllowed=false")
	}
	if got.ActiveEvacuation.NextAction != "stop_target" {
		t.Fatalf("NextAction=%q", got.ActiveEvacuation.NextAction)
	}
	if len(got.ActiveEvacuation.BlockingReasons) != 0 {
		t.Fatalf("BlockingReasons=%v", got.ActiveEvacuation.BlockingReasons)
	}
	if repo.values[engineRebalanceEvacuationReadyForStopByKey] != "user:11" {
		t.Fatalf("stored ready_for_stop_by=%q", repo.values[engineRebalanceEvacuationReadyForStopByKey])
	}
}

func TestEngineRoutingDrainStatus_ActiveEvacuationReadyToFinishWhenTargetMissing(t *testing.T) {
	uc := Usecase{
		Configs: &fakeConfigRepo{
			values: map[string]string{
				engineRebalanceDrainingEngineIDsKey:        "engine-b",
				engineRebalanceDrainingPodNamesKey:         "pod-b",
				engineRebalanceEvacuationEngineIDKey:       "engine-b",
				engineRebalanceEvacuationPodNameKey:        "pod-b",
				engineRebalanceEvacuationRequestedByKey:    "user:42",
				engineRebalanceEvacuationReadyForStopAtKey: "2026-03-12T10:00:00Z",
				engineRebalanceEvacuationReadyForStopByKey: "user:42",
			},
		},
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 5},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a", Addr: "engine-a:50052", Zone: "a"},
			},
		},
	}

	got, err := uc.GetEngineRoutingDrainStatus(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("GetEngineRoutingDrainStatus error: %v", err)
	}
	if got.ActiveEvacuation == nil {
		t.Fatalf("expected ActiveEvacuation")
	}
	if got.ActiveEvacuation.TargetReady {
		t.Fatalf("expected TargetReady=false")
	}
	if !got.ActiveEvacuation.ReadyForStop {
		t.Fatalf("expected ReadyForStop=true")
	}
	if !got.ActiveEvacuation.OwnershipStabilized {
		t.Fatalf("expected OwnershipStabilized=true")
	}
	if got.ActiveEvacuation.StopAllowed {
		t.Fatalf("expected StopAllowed=false")
	}
	if got.ActiveEvacuation.AbortAllowed {
		t.Fatalf("expected AbortAllowed=false")
	}
	if !got.ActiveEvacuation.FinishAllowed {
		t.Fatalf("expected FinishAllowed=true")
	}
	if got.ActiveEvacuation.NextAction != "finish" {
		t.Fatalf("NextAction=%q", got.ActiveEvacuation.NextAction)
	}
	if len(got.ActiveEvacuation.BlockingReasons) != 0 {
		t.Fatalf("BlockingReasons=%v", got.ActiveEvacuation.BlockingReasons)
	}
}

func TestEngineRoutingDrainStatus_ReportsLastCompletedEvacuation(t *testing.T) {
	uc := Usecase{
		Configs: &fakeConfigRepo{
			values: map[string]string{
				engineRebalanceLastCompletedEngineIDKey: "engine-b",
				engineRebalanceLastCompletedPodNameKey:  "pod-b",
				engineRebalanceLastCompletedAtKey:       "2026-03-12T10:05:00Z",
				engineRebalanceLastCompletedByKey:       "user:42",
			},
		},
		Leases:          fakeLeaseRepo{},
		EngineDirectory: fakeEngineDirectory{},
	}

	got, err := uc.GetEngineRoutingDrainStatus(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("GetEngineRoutingDrainStatus error: %v", err)
	}
	if got.LastCompletedEvacuation == nil {
		t.Fatalf("expected LastCompletedEvacuation")
	}
	if got.LastCompletedEvacuation.EngineID != "engine-b" || got.LastCompletedEvacuation.PodName != "pod-b" {
		t.Fatalf("LastCompletedEvacuation=%+v", got.LastCompletedEvacuation)
	}
	if got.LastCompletedEvacuation.CompletedBy != "user:42" {
		t.Fatalf("CompletedBy=%q", got.LastCompletedEvacuation.CompletedBy)
	}
	if got.LastCompletedEvacuation.CompletedAt == nil || got.LastCompletedEvacuation.CompletedAt.UTC().Format("2006-01-02T15:04:05Z") != "2026-03-12T10:05:00Z" {
		t.Fatalf("CompletedAt=%v", got.LastCompletedEvacuation.CompletedAt)
	}
}

func TestAdvanceEngineRoutingEvacuation_ExecutesFinish(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:        "engine-b",
			engineRebalanceDrainingPodNamesKey:         "pod-b",
			engineRebalanceEvacuationEngineIDKey:       "engine-b",
			engineRebalanceEvacuationPodNameKey:        "pod-b",
			engineRebalanceEvacuationRequestedByKey:    "user:42",
			engineRebalanceEvacuationReadyForStopAtKey: "2026-03-12T10:00:00Z",
			engineRebalanceEvacuationReadyForStopByKey: "user:42",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 5},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a", Addr: "engine-a:50052", Zone: "a"},
			},
		},
	}

	got, err := uc.AdvanceEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, AdvanceEngineRoutingEvacuationInput{})
	if err != nil {
		t.Fatalf("AdvanceEngineRoutingEvacuation error: %v", err)
	}
	if got.ExecutedAction != "finish" {
		t.Fatalf("ExecutedAction=%q", got.ExecutedAction)
	}
	if got.Status.ActiveEvacuation != nil {
		t.Fatalf("expected ActiveEvacuation=nil, got %+v", got.Status.ActiveEvacuation)
	}
	if got.Status.LastCompletedEvacuation == nil {
		t.Fatalf("expected LastCompletedEvacuation")
	}
	if got.Status.LastCompletedEvacuation.EngineID != "engine-b" {
		t.Fatalf("LastCompletedEvacuation=%+v", got.Status.LastCompletedEvacuation)
	}
	if got.Status.DrainInProgress {
		t.Fatalf("expected DrainInProgress=false")
	}
}

func TestEngineRoutingDrainStatus_ActiveEvacuationWaitsForLeaseReleaseAfterStop(t *testing.T) {
	uc := Usecase{
		Configs: &fakeConfigRepo{
			values: map[string]string{
				engineRebalanceDrainingEngineIDsKey:        "engine-b",
				engineRebalanceDrainingPodNamesKey:         "pod-b",
				engineRebalanceEvacuationEngineIDKey:       "engine-b",
				engineRebalanceEvacuationPodNameKey:        "pod-b",
				engineRebalanceEvacuationRequestedByKey:    "user:42",
				engineRebalanceEvacuationReadyForStopAtKey: "2026-03-12T10:00:00Z",
				engineRebalanceEvacuationReadyForStopByKey: "user:42",
			},
		},
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 5},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 2},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a", Addr: "engine-a:50052", Zone: "a"},
			},
		},
	}

	got, err := uc.GetEngineRoutingDrainStatus(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("GetEngineRoutingDrainStatus error: %v", err)
	}
	if got.ActiveEvacuation == nil {
		t.Fatalf("expected ActiveEvacuation")
	}
	if got.ActiveEvacuation.TargetReady {
		t.Fatalf("expected TargetReady=false")
	}
	if got.ActiveEvacuation.TargetActiveDvrLeases != 2 {
		t.Fatalf("TargetActiveDvrLeases=%d", got.ActiveEvacuation.TargetActiveDvrLeases)
	}
	if got.ActiveEvacuation.OwnershipStabilized {
		t.Fatalf("expected OwnershipStabilized=false")
	}
	if got.ActiveEvacuation.StopAllowed {
		t.Fatalf("expected StopAllowed=false")
	}
	if got.ActiveEvacuation.AbortAllowed {
		t.Fatalf("expected AbortAllowed=false")
	}
	if got.ActiveEvacuation.FinishAllowed {
		t.Fatalf("expected FinishAllowed=false")
	}
	if got.ActiveEvacuation.NextAction != "wait_for_lease_release" {
		t.Fatalf("NextAction=%q", got.ActiveEvacuation.NextAction)
	}
	if len(got.ActiveEvacuation.BlockingReasons) != 1 || got.ActiveEvacuation.BlockingReasons[0] != "leases_remaining_after_stop" {
		t.Fatalf("BlockingReasons=%v", got.ActiveEvacuation.BlockingReasons)
	}
}

func TestEngineRoutingDrainStatus_ActiveEvacuationWaitsForSafeToStop(t *testing.T) {
	uc := Usecase{
		Configs: &fakeConfigRepo{
			values: map[string]string{
				engineRebalanceDrainingEngineIDsKey:     "engine-b",
				engineRebalanceDrainingPodNamesKey:      "pod-b",
				engineRebalanceEvacuationEngineIDKey:    "engine-b",
				engineRebalanceEvacuationPodNameKey:     "pod-b",
				engineRebalanceEvacuationRequestedByKey: "user:42",
			},
		},
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 5},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 1},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a", Addr: "engine-a:50052", Zone: "a"},
				{EngineID: "engine-b", PodName: "pod-b", Addr: "engine-b:50052", Zone: "b"},
			},
		},
	}

	got, err := uc.GetEngineRoutingDrainStatus(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("GetEngineRoutingDrainStatus error: %v", err)
	}
	if got.ActiveEvacuation == nil {
		t.Fatalf("expected ActiveEvacuation")
	}
	if !got.ActiveEvacuation.TargetReady {
		t.Fatalf("expected TargetReady=true")
	}
	if got.ActiveEvacuation.TargetSafeToStop {
		t.Fatalf("expected TargetSafeToStop=false")
	}
	if got.ActiveEvacuation.StopAllowed {
		t.Fatalf("expected StopAllowed=false")
	}
	if !got.ActiveEvacuation.AbortAllowed {
		t.Fatalf("expected AbortAllowed=true")
	}
	if got.ActiveEvacuation.FinishAllowed {
		t.Fatalf("expected FinishAllowed=false")
	}
	if got.ActiveEvacuation.NextAction != "wait_for_evacuation" {
		t.Fatalf("NextAction=%q", got.ActiveEvacuation.NextAction)
	}
	if len(got.ActiveEvacuation.BlockingReasons) != 1 || got.ActiveEvacuation.BlockingReasons[0] != "target_not_safe_to_stop" {
		t.Fatalf("BlockingReasons=%v", got.ActiveEvacuation.BlockingReasons)
	}
}

func TestFinishEngineRoutingEvacuation_RejectsTargetWithRemainingLeasesAfterStop(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:        "engine-b",
			engineRebalanceDrainingPodNamesKey:         "pod-b",
			engineRebalanceEvacuationEngineIDKey:       "engine-b",
			engineRebalanceEvacuationPodNameKey:        "pod-b",
			engineRebalanceEvacuationRequestedByKey:    "user:7",
			engineRebalanceEvacuationReadyForStopAtKey: "2026-03-12T10:00:00Z",
			engineRebalanceEvacuationReadyForStopByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 1},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
			},
		},
	}

	_, err := uc.FinishEngineRoutingEvacuation(context.Background(), requestcontext.RequestContext{}, FinishEngineRoutingEvacuationInput{})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestMarkEngineRoutingEvacuationReadyForStop_RejectsUnsafeTarget(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey:     "engine-b",
			engineRebalanceDrainingPodNamesKey:      "pod-b",
			engineRebalanceEvacuationEngineIDKey:    "engine-b",
			engineRebalanceEvacuationPodNameKey:     "pod-b",
			engineRebalanceEvacuationRequestedByKey: "user:7",
		},
	}
	uc := Usecase{
		Configs: repo,
		Leases: fakeLeaseRepo{
			counts: []leaseentity.OwnerCount{
				{OwnerEngineID: "engine-a", ActiveDvrCount: 4},
				{OwnerEngineID: "engine-b", ActiveDvrCount: 1},
			},
		},
		EngineDirectory: fakeEngineDirectory{
			targets: []routingservice.EngineTarget{
				{EngineID: "engine-a", PodName: "pod-a"},
				{EngineID: "engine-b", PodName: "pod-b"},
			},
		},
	}

	_, err := uc.MarkEngineRoutingEvacuationReadyForStop(context.Background(), requestcontext.RequestContext{}, MarkEngineRoutingEvacuationReadyForStopInput{})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}
