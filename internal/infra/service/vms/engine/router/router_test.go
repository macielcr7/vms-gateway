package router

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	leaseentity "github.com/macielcr7/vms-gateway/internal/domain/entity/lease/dvr_engine_lease"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	sharedmetrics "github.com/macielcr7/vms-gateway/internal/infra/service/shared/metrics"
	grpcengine "github.com/macielcr7/vms-gateway/internal/infra/service/vms/engine/grpc"
)

type directoryStub struct {
	targets []routingservice.EngineTarget
}

func (d directoryStub) ListReady(context.Context) ([]routingservice.EngineTarget, error) {
	return append([]routingservice.EngineTarget(nil), d.targets...), nil
}

type leaseStub struct {
	lease leaseentity.Lease
}

func (l leaseStub) GetDvrLease(context.Context, requestcontext.RequestContext, uint64) (leaseentity.Lease, error) {
	return l.lease, nil
}

func (l leaseStub) CountActiveDvrLeasesByOwner(context.Context, requestcontext.RequestContext) ([]leaseentity.OwnerCount, error) {
	return nil, nil
}

type poolStub struct {
	getFn func(context.Context, string) (grpcengine.RawClient, error)
}

func (p poolStub) Acquire(ctx context.Context, addr string) (grpcengine.RawClient, func(), error) {
	client, err := p.getFn(ctx, addr)
	return client, func() {}, err
}

func (p poolStub) AcquireReady(ctx context.Context, addr string) (grpcengine.RawClient, func(), error) {
	return p.Acquire(ctx, addr)
}

type poolWithPreflightStub struct {
	poolStub
	preflightFn func(context.Context, string) error
}

func (p poolWithPreflightStub) AcquireReady(ctx context.Context, addr string) (grpcengine.RawClient, func(), error) {
	client, release, err := p.Acquire(ctx, addr)
	if err != nil {
		return nil, nil, err
	}
	if err := p.preflightFn(ctx, addr); err != nil {
		release()
		return nil, nil, err
	}
	return client, release, nil
}

type endpointStub struct {
	discoverDvrCatalogFn func(context.Context, requestcontext.RequestContext, interfaces.DiscoverDvrCatalogInput) (grpcengine.DiscoverDvrCatalogResult, error)
	ensureDvrSessionFn   func(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (grpcengine.EnsureDvrSessionResult, error)
	startLiveFn          func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (grpcengine.StartLiveResult, error)
	stopLiveFn           func(context.Context, requestcontext.RequestContext, interfaces.StopLiveInput) (grpcengine.StopLiveResult, error)
	startRecordFn        func(context.Context, requestcontext.RequestContext, interfaces.StartRecordInput) (grpcengine.StartRecordResult, error)
	downloadReplayFn     func(context.Context, requestcontext.RequestContext, interfaces.DownloadReplayInput) (grpcengine.DownloadReplayResult, error)
}

func (e endpointStub) DiscoverDvrCatalogRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (grpcengine.DiscoverDvrCatalogResult, error) {
	return e.discoverDvrCatalogFn(ctx, rctx, in)
}

func (e endpointStub) EnsureDvrSessionRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput) (grpcengine.EnsureDvrSessionResult, error) {
	return e.ensureDvrSessionFn(ctx, rctx, in)
}

func (e endpointStub) StartLiveRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput) (grpcengine.StartLiveResult, error) {
	return e.startLiveFn(ctx, rctx, in)
}
func (e endpointStub) StopLiveRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (grpcengine.StopLiveResult, error) {
	return e.stopLiveFn(ctx, rctx, in)
}
func (e endpointStub) StartRecordRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartRecordInput) (grpcengine.StartRecordResult, error) {
	return e.startRecordFn(ctx, rctx, in)
}
func (e endpointStub) DownloadReplayRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DownloadReplayInput) (grpcengine.DownloadReplayResult, error) {
	return e.downloadReplayFn(ctx, rctx, in)
}

type endpointWithMediaConversionConfigUpdate struct {
	endpointStub
	updateFn func(context.Context, requestcontext.RequestContext, interfaces.MediaConversionConfigUpdateInput) (grpcengine.UpdateMediaConversionConfigResult, error)
}

func (e endpointWithMediaConversionConfigUpdate) UpdateMediaConversionConfig(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.MediaConversionConfigUpdateInput) (grpcengine.UpdateMediaConversionConfigResult, error) {
	return e.updateFn(ctx, rctx, in)
}

type alertRepoSpy struct {
	inputs []alertrepo.UpsertInput
}

type stalledConflictAlertPublisher struct{}

func (stalledConflictAlertPublisher) UpsertAlert(ctx context.Context, _ requestcontext.RequestContext, _ alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	<-ctx.Done()
	return alertentity.Alert{}, false, ctx.Err()
}

func TestRouter_ConflictAlertHasOwnShortTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &Router{
			Alerts:          stalledConflictAlertPublisher{},
			ConflictTracker: NewConflictTracker(1, time.Minute, time.Minute),
		}
		started := time.Now()
		r.handleOwnershipConflict(t.Context(), requestcontext.RequestContext{}, "start_live", 42, &grpcengine.OwnershipConflict{})
		if elapsed := time.Since(started); elapsed != conflictAlertTimeout {
			t.Fatalf("alert elapsed=%v want %v", elapsed, conflictAlertTimeout)
		}
	})
}

func (s *alertRepoSpy) UpsertAlert(_ context.Context, _ requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	s.inputs = append(s.inputs, input)
	return alertentity.Alert{ID: uint64(len(s.inputs))}, false, nil
}

func (*alertRepoSpy) ListAlerts(context.Context, requestcontext.RequestContext, alertrepo.ListFilter) ([]alertentity.Alert, error) {
	panic("not used")
}

func (*alertRepoSpy) AcknowledgeAlert(context.Context, requestcontext.RequestContext, uint64, *uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func (*alertRepoSpy) ResolveAlert(context.Context, requestcontext.RequestContext, uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func TestRouter_NotifyMediaConversionConfigBroadcastsToReadyEngines(t *testing.T) {
	calls := make(map[string]bool)
	r := Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{
			{EngineID: "engine-a", Addr: "engine-a:50052"},
			{EngineID: "engine-b", Addr: "engine-b:50052"},
		}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			return endpointWithMediaConversionConfigUpdate{
				updateFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.MediaConversionConfigUpdateInput) (grpcengine.UpdateMediaConversionConfigResult, error) {
					if !in.AutoConversionEnabled {
						t.Fatalf("expected auto conversion enabled")
					}
					calls[addr] = true
					return grpcengine.UpdateMediaConversionConfigResult{Applied: true, Message: "applied"}, nil
				},
			}, nil
		}},
	}

	err := r.NotifyMediaConversionConfig(context.Background(), requestcontext.RequestContext{}, interfaces.MediaConversionConfigUpdateInput{
		AutoConversionEnabled: true,
	})
	if err != nil {
		t.Fatalf("NotifyMediaConversionConfig error: %v", err)
	}
	if !calls["engine-a:50052"] || !calls["engine-b:50052"] || len(calls) != 2 {
		t.Fatalf("expected config push to all engines, got %#v", calls)
	}
	pending, generation, _, ok := r.pendingMediaConversionConfigSnapshot()
	if !ok || !pending.AutoConversionEnabled {
		t.Fatalf("expected successful config push to keep discovery window pending, got %#v ok=%v", pending, ok)
	}
	remaining, ok := r.pendingMediaConversionConfigTargets(generation, []routingservice.EngineTarget{
		{EngineID: "engine-a", Addr: "engine-a:50052"},
		{EngineID: "engine-b", Addr: "engine-b:50052"},
	})
	if !ok || len(remaining) != 0 {
		t.Fatalf("expected all current engines to be marked delivered, remaining=%#v ok=%v", remaining, ok)
	}
}

func TestRouter_NotifyMediaConversionConfigKeepsPendingOnPartialFailure(t *testing.T) {
	r := Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{
			{EngineID: "engine-a", Addr: "engine-a:50052"},
			{EngineID: "engine-b", Addr: "engine-b:50052"},
		}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			if addr == "engine-b:50052" {
				return nil, errors.New("dial failed")
			}
			return endpointWithMediaConversionConfigUpdate{
				updateFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.MediaConversionConfigUpdateInput) (grpcengine.UpdateMediaConversionConfigResult, error) {
					return grpcengine.UpdateMediaConversionConfigResult{Applied: true, Message: "applied"}, nil
				},
			}, nil
		}},
	}

	err := r.NotifyMediaConversionConfig(context.Background(), requestcontext.RequestContext{}, interfaces.MediaConversionConfigUpdateInput{
		AutoConversionEnabled: true,
	})
	if err == nil || !strings.Contains(err.Error(), "engine-b:50052") {
		t.Fatalf("expected partial config push error with failed engine addr, got %v", err)
	}
	pending, ok := r.pendingMediaConversionConfig()
	if !ok || !pending.AutoConversionEnabled {
		t.Fatalf("expected partial config push to keep latest config pending, got %#v ok=%v", pending, ok)
	}
	_, generation, _, ok := r.pendingMediaConversionConfigSnapshot()
	if !ok {
		t.Fatalf("expected pending generation after partial failure")
	}
	remaining, ok := r.pendingMediaConversionConfigTargets(generation, []routingservice.EngineTarget{
		{EngineID: "engine-a", Addr: "engine-a:50052"},
		{EngineID: "engine-b", Addr: "engine-b:50052"},
	})
	if !ok || len(remaining) != 1 || remaining[0].Addr != "engine-b:50052" {
		t.Fatalf("expected only failed engine to remain pending, remaining=%#v ok=%v", remaining, ok)
	}
	r.mediaConfigMu.Lock()
	r.clearPendingMediaConversionConfigLocked()
	r.mediaConfigMu.Unlock()
}

func TestRouter_NotifyMediaConversionConfigRetriesLateReadyEngineDuringDiscoveryWindow(t *testing.T) {
	calls := make(map[string]int)
	r := Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{
			{EngineID: "engine-a", Addr: "engine-a:50052"},
		}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			return endpointWithMediaConversionConfigUpdate{
				updateFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.MediaConversionConfigUpdateInput) (grpcengine.UpdateMediaConversionConfigResult, error) {
					if !in.AutoConversionEnabled {
						t.Fatalf("expected auto conversion enabled")
					}
					calls[addr]++
					return grpcengine.UpdateMediaConversionConfigResult{Applied: true, Message: "applied"}, nil
				},
			}, nil
		}},
	}

	err := r.NotifyMediaConversionConfig(context.Background(), requestcontext.RequestContext{}, interfaces.MediaConversionConfigUpdateInput{
		AutoConversionEnabled: true,
	})
	if err != nil {
		t.Fatalf("NotifyMediaConversionConfig error: %v", err)
	}

	pending, generation, _, ok := r.pendingMediaConversionConfigSnapshot()
	if !ok {
		t.Fatalf("expected pending discovery window after initial push")
	}
	lateReadyTargets, ok := r.pendingMediaConversionConfigTargets(generation, []routingservice.EngineTarget{
		{EngineID: "engine-a", Addr: "engine-a:50052"},
		{EngineID: "engine-b", Addr: "engine-b:50052"},
	})
	if !ok || len(lateReadyTargets) != 1 || lateReadyTargets[0].Addr != "engine-b:50052" {
		t.Fatalf("expected only late engine to require config push, targets=%#v ok=%v", lateReadyTargets, ok)
	}

	result := r.pushMediaConversionConfigToTargets(context.Background(), requestcontext.RequestContext{}, lateReadyTargets, pending)
	if len(result.failures) > 0 {
		t.Fatalf("late ready push failed: %v", result.failures)
	}
	r.markMediaConversionConfigDelivered(generation, result.delivered)

	if calls["engine-a:50052"] != 1 || calls["engine-b:50052"] != 1 {
		t.Fatalf("unexpected calls after late delivery: %#v", calls)
	}
	remaining, ok := r.pendingMediaConversionConfigTargets(generation, []routingservice.EngineTarget{
		{EngineID: "engine-a", Addr: "engine-a:50052"},
		{EngineID: "engine-b", Addr: "engine-b:50052"},
	})
	if !ok || len(remaining) != 0 {
		t.Fatalf("expected late engine to be marked delivered, remaining=%#v ok=%v", remaining, ok)
	}
}

func TestRouter_StartLiveRetriesOnOwnershipConflict(t *testing.T) {
	firstCalled := 0
	secondCalled := 0
	r := Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{{EngineID: "engine-a", Addr: "engine-a:50052"}}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			switch addr {
			case "engine-a:50052":
				return endpointStub{
					startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (grpcengine.StartLiveResult, error) {
						firstCalled++
						return grpcengine.StartLiveResult{
							Accepted: false,
							Message:  "ownership_conflict",
							OwnershipConflict: &grpcengine.OwnershipConflict{
								DvrID:         10,
								OwnerEngineID: "engine-b",
								OwnerAddr:     "engine-b:50052",
							},
						}, nil
					},
				}, nil
			case "engine-b:50052":
				return endpointStub{
					startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (grpcengine.StartLiveResult, error) {
						secondCalled++
						return grpcengine.StartLiveResult{Accepted: true, Message: "ok", StreamID: "camera-10-1"}, nil
					},
				}, nil
			default:
				return nil, nil
			}
		}},
		RetryMax: 1,
	}

	accepted, message, streamID, err := r.StartLive(context.Background(), requestcontext.RequestContext{}, interfaces.StartLiveInput{
		Dvr:      interfaces.DvrRuntime{ID: 10},
		CameraID: 1,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !accepted || message != "ok" || streamID != "camera-10-1" {
		t.Fatalf("unexpected response accepted=%v message=%q stream_id=%q", accepted, message, streamID)
	}
	if firstCalled != 1 || secondCalled != 1 {
		t.Fatalf("unexpected call counts first=%d second=%d", firstCalled, secondCalled)
	}
}

func TestRouter_StartLiveMovesToAnotherCandidateOnlyOnPreflightFailure(t *testing.T) {
	targets := []routingservice.EngineTarget{
		{EngineID: "engine-a", Addr: "engine-a:50052"},
		{EngineID: "engine-b", Addr: "engine-b:50052"},
	}
	selected, err := (routingservice.EnginePicker{}).Pick(10, targets)
	if err != nil {
		t.Fatalf("Pick() err=%v", err)
	}
	other := targets[0]
	if other.Addr == selected.Addr {
		other = targets[1]
	}
	calls := map[string]int{}
	r := Router{
		Directory: directoryStub{targets: targets},
		Pool: poolWithPreflightStub{
			poolStub: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
				return endpointStub{startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (grpcengine.StartLiveResult, error) {
					calls[addr]++
					return grpcengine.StartLiveResult{Accepted: true, Message: "ok", StreamID: "camera-10-1"}, nil
				}}, nil
			}},
			preflightFn: func(_ context.Context, addr string) error {
				if addr == selected.Addr {
					return errors.New("transport unavailable before dispatch")
				}
				return nil
			},
		},
		RetryMax: 1,
	}

	accepted, _, _, err := r.StartLive(context.Background(), requestcontext.RequestContext{}, interfaces.StartLiveInput{
		Dvr: interfaces.DvrRuntime{ID: 10}, CameraID: 1,
	})
	if err != nil || !accepted {
		t.Fatalf("StartLive() accepted=%v err=%v", accepted, err)
	}
	if calls[selected.Addr] != 0 || calls[other.Addr] != 1 {
		t.Fatalf("RPC calls by candidate=%v; preflight-failed candidate must receive no RPC", calls)
	}
}

func TestRouter_StartLiveDoesNotRetryUnavailableAfterRPCDispatch(t *testing.T) {
	targets := []routingservice.EngineTarget{
		{EngineID: "engine-a", Addr: "engine-a:50052"},
		{EngineID: "engine-b", Addr: "engine-b:50052"},
	}
	selected, err := (routingservice.EnginePicker{}).Pick(10, targets)
	if err != nil {
		t.Fatalf("Pick() err=%v", err)
	}
	other := targets[0]
	if other.Addr == selected.Addr {
		other = targets[1]
	}
	calls := map[string]int{}
	r := Router{
		Directory: directoryStub{targets: targets},
		Pool: poolWithPreflightStub{
			poolStub: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
				return endpointStub{startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (grpcengine.StartLiveResult, error) {
					calls[addr]++
					if addr == selected.Addr {
						return grpcengine.StartLiveResult{}, context.DeadlineExceeded
					}
					return grpcengine.StartLiveResult{Accepted: true}, nil
				}}, nil
			}},
			preflightFn: func(context.Context, string) error { return nil },
		},
		RetryMax: 1,
	}
	_, _, _, err = r.StartLive(context.Background(), requestcontext.RequestContext{}, interfaces.StartLiveInput{
		Dvr: interfaces.DvrRuntime{ID: 10}, CameraID: 1,
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("StartLive() err=%v want deadline exceeded", err)
	}
	if calls[selected.Addr] != 1 || calls[other.Addr] != 0 {
		t.Fatalf("RPC calls by candidate=%v; an ambiguous dispatched mutation must not fail over", calls)
	}
}

func TestRouter_StopLiveUsesLeaseOwnerAddr(t *testing.T) {
	called := 0
	r := Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{{EngineID: "engine-a", Addr: "engine-a:50052"}}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			if addr != "engine-b:50052" {
				t.Fatalf("unexpected addr=%q", addr)
			}
			return endpointStub{
				stopLiveFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.StopLiveInput) (grpcengine.StopLiveResult, error) {
					called++
					if in.DvrID != 10 || in.CameraID != 1 {
						t.Fatalf("unexpected stop input: %+v", in)
					}
					return grpcengine.StopLiveResult{Stopped: true, Message: "stopped"}, nil
				},
			}, nil
		}},
		Leases:   leaseStub{lease: leaseentity.Lease{DvrID: 10, OwnerAddr: "engine-b:50052"}},
		RetryMax: 1,
	}

	stopped, message, err := r.StopLive(context.Background(), requestcontext.RequestContext{}, interfaces.StopLiveInput{
		DvrID:    10,
		CameraID: 1,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !stopped || message != "stopped" {
		t.Fatalf("unexpected response stopped=%v message=%q", stopped, message)
	}
	if called != 1 {
		t.Fatalf("expected stop call once, got %d", called)
	}
}

func TestRouter_StartLiveSkipsRetryWhenDisabled(t *testing.T) {
	secondCalled := 0
	r := Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{{EngineID: "engine-a", Addr: "engine-a:50052"}}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			switch addr {
			case "engine-a:50052":
				return endpointStub{
					startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (grpcengine.StartLiveResult, error) {
						return grpcengine.StartLiveResult{
							Accepted: false,
							Message:  "ownership_conflict",
							OwnershipConflict: &grpcengine.OwnershipConflict{
								DvrID:         10,
								OwnerEngineID: "engine-b",
								OwnerAddr:     "engine-b:50052",
							},
						}, nil
					},
				}, nil
			case "engine-b:50052":
				secondCalled++
				t.Fatalf("unexpected retry when reroute is disabled")
			}
			return nil, nil
		}},
		RetryMax: 0,
	}

	accepted, message, _, err := r.StartLive(context.Background(), requestcontext.RequestContext{}, interfaces.StartLiveInput{
		Dvr:      interfaces.DvrRuntime{ID: 10},
		CameraID: 1,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if accepted || message != "ownership_conflict" {
		t.Fatalf("unexpected response accepted=%v message=%q", accepted, message)
	}
	if secondCalled != 0 {
		t.Fatalf("expected no retry, got %d", secondCalled)
	}
}

func TestRouter_ObserveMetrics(t *testing.T) {
	collector := sharedmetrics.NewCollector()
	r := Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{{EngineID: "engine-a", Addr: "engine-a:50052"}}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			switch addr {
			case "engine-a:50052":
				return endpointStub{
					startRecordFn: func(context.Context, requestcontext.RequestContext, interfaces.StartRecordInput) (grpcengine.StartRecordResult, error) {
						return grpcengine.StartRecordResult{
							Accepted: false,
							Message:  "ownership_conflict",
							OwnershipConflict: &grpcengine.OwnershipConflict{
								DvrID:         10,
								OwnerEngineID: "engine-b",
								OwnerAddr:     "engine-b:50052",
							},
						}, nil
					},
				}, nil
			case "engine-b:50052":
				return endpointStub{
					startRecordFn: func(context.Context, requestcontext.RequestContext, interfaces.StartRecordInput) (grpcengine.StartRecordResult, error) {
						return grpcengine.StartRecordResult{Accepted: true, Message: "ok", RecordingID: 22}, nil
					},
				}, nil
			default:
				return nil, nil
			}
		}},
		RetryMax: 1,
		Metrics:  collector,
	}

	_, _, _, err := r.StartRecord(context.Background(), requestcontext.RequestContext{}, interfaces.StartRecordInput{
		Dvr:         interfaces.DvrRuntime{ID: 10},
		CameraID:    1,
		RecordingID: 22,
		FilePath:    "recordings/10.dav",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	out := collector.PrometheusText()
	if !strings.Contains(out, `vms_gateway_engine_route_retry_total{operation="start_record"} 1`) {
		t.Fatalf("expected retry metric, got:\n%s", out)
	}
	if !strings.Contains(out, `vms_gateway_engine_ownership_conflict_total{operation="start_record"} 1`) {
		t.Fatalf("expected ownership conflict metric, got:\n%s", out)
	}
	if !strings.Contains(out, `vms_gateway_engine_route_total{operation="start_record",result="accepted"} 1`) {
		t.Fatalf("expected accepted metric, got:\n%s", out)
	}
	if !strings.Contains(out, "vms_gateway_engines_ready 1") {
		t.Fatalf("expected engines ready gauge, got:\n%s", out)
	}
}

func TestRouter_StartLiveEmitsLeaseConflictStormAlert(t *testing.T) {
	alerts := &alertRepoSpy{}
	tracker := NewConflictTracker(2, time.Minute, 5*time.Minute)
	if tracker == nil {
		t.Fatalf("expected tracker")
	}
	now := time.Date(2026, time.March, 9, 12, 0, 0, 0, time.UTC)
	tracker.now = func() time.Time { return now }

	r := Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{{EngineID: "engine-a", Addr: "engine-a:50052"}}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			if addr != "engine-a:50052" {
				t.Fatalf("unexpected addr=%q", addr)
			}
			return endpointStub{
				startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (grpcengine.StartLiveResult, error) {
					return grpcengine.StartLiveResult{
						Accepted: false,
						Message:  "ownership_conflict",
						OwnershipConflict: &grpcengine.OwnershipConflict{
							DvrID:         10,
							OwnerEngineID: "engine-b",
							OwnerAddr:     "engine-b:50052",
						},
					}, nil
				},
			}, nil
		}},
		Alerts:          alerts,
		ConflictTracker: tracker,
		RetryMax:        0,
	}

	for i := 0; i < 2; i++ {
		_, _, _, err := r.StartLive(context.Background(), requestcontext.RequestContext{}, interfaces.StartLiveInput{
			Dvr:      interfaces.DvrRuntime{ID: 10},
			CameraID: 1,
		})
		if err != nil {
			t.Fatalf("unexpected err on iter %d: %v", i, err)
		}
		now = now.Add(10 * time.Second)
	}

	if len(alerts.inputs) != 1 {
		t.Fatalf("alerts=%d want 1", len(alerts.inputs))
	}
	if alerts.inputs[0].AlertType != "LEASE_CONFLICT_STORM" {
		t.Fatalf("alert_type=%q", alerts.inputs[0].AlertType)
	}
	if alerts.inputs[0].Severity != alertentity.SeverityMedium {
		t.Fatalf("severity=%q", alerts.inputs[0].Severity)
	}
}
