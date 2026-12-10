package system

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	engineroutingstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_status"
)

func TestEngineRoutingEvacuationState_RoundTrip(t *testing.T) {
	repo := &fakeConfigRepo{values: map[string]string{}}
	uc := Usecase{Configs: repo}
	startedAt := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	readyForStopAt := startedAt.Add(2 * time.Minute)

	err := uc.setEngineRoutingEvacuationState(context.Background(), requestcontext.RequestContext{}, engineroutingstatus.Evacuation{
		EngineID:       "ENGINE-A",
		PodName:        "Pod-A",
		StartedAt:      &startedAt,
		RequestedBy:    "user:7",
		ReadyForStop:   true,
		ReadyForStopAt: &readyForStopAt,
		ReadyForStopBy: "user:8",
	})
	if err != nil {
		t.Fatalf("setEngineRoutingEvacuationState error: %v", err)
	}

	got, ok, err := uc.getEngineRoutingEvacuationState(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("getEngineRoutingEvacuationState error: %v", err)
	}
	if !ok {
		t.Fatalf("expected state to exist")
	}
	if got.EngineID != "engine-a" || got.PodName != "pod-a" {
		t.Fatalf("got=%+v", got)
	}
	if got.StartedAt == nil || !got.StartedAt.Equal(startedAt) {
		t.Fatalf("StartedAt=%v", got.StartedAt)
	}
	if !got.ReadyForStop || got.ReadyForStopAt == nil || !got.ReadyForStopAt.Equal(readyForStopAt) {
		t.Fatalf("ReadyForStop=%v ReadyForStopAt=%v", got.ReadyForStop, got.ReadyForStopAt)
	}
	if got.ReadyForStopBy != "user:8" {
		t.Fatalf("ReadyForStopBy=%q", got.ReadyForStopBy)
	}
}

func TestEngineRoutingEvacuationState_InvalidTimestampReturnsUnavailable(t *testing.T) {
	uc := Usecase{Configs: &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceEvacuationEngineIDKey:  "engine-a",
			engineRebalanceEvacuationStartedAtKey: "bad-timestamp",
		},
	}}

	_, _, err := uc.getEngineRoutingEvacuationState(context.Background(), requestcontext.RequestContext{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestEngineRoutingCompletedEvacuationState_RollsBackOnFailure(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceLastCompletedEngineIDKey: "engine-old",
			engineRebalanceLastCompletedPodNameKey:  "pod-old",
			engineRebalanceLastCompletedAtKey:       "2026-03-14T10:00:00Z",
			engineRebalanceLastCompletedByKey:       "user:1",
		},
		setErrByKey: map[string]error{
			engineRebalanceLastCompletedByKey: interfaces.ErrUnavailable,
		},
	}
	uc := Usecase{Configs: repo}
	completedAt := time.Date(2026, 3, 14, 11, 0, 0, 0, time.UTC)

	err := uc.setEngineRoutingCompletedEvacuationState(context.Background(), requestcontext.RequestContext{}, engineroutingstatus.CompletedEvacuation{
		EngineID:    "engine-new",
		PodName:     "pod-new",
		CompletedAt: &completedAt,
		CompletedBy: "user:9",
	})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
	if repo.values[engineRebalanceLastCompletedEngineIDKey] != "engine-old" {
		t.Fatalf("engine rollback=%q", repo.values[engineRebalanceLastCompletedEngineIDKey])
	}
	if repo.values[engineRebalanceLastCompletedPodNameKey] != "pod-old" {
		t.Fatalf("pod rollback=%q", repo.values[engineRebalanceLastCompletedPodNameKey])
	}
	if repo.values[engineRebalanceLastCompletedByKey] != "user:1" {
		t.Fatalf("by rollback=%q", repo.values[engineRebalanceLastCompletedByKey])
	}
}

func TestBuildEngineRoutingRequestedBy_PrefersUserThenSource(t *testing.T) {
	if got := buildEngineRoutingRequestedBy(requestcontext.RequestContext{UserID: 9, SourceService: "svc"}); got != "user:9" {
		t.Fatalf("got=%q", got)
	}
	if got := buildEngineRoutingRequestedBy(requestcontext.RequestContext{SourceService: "scheduler"}); got != "scheduler" {
		t.Fatalf("got=%q", got)
	}
	if got := buildEngineRoutingRequestedBy(requestcontext.RequestContext{}); got != "unknown" {
		t.Fatalf("got=%q", got)
	}
}
