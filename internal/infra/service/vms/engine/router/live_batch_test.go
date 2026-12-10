package router

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcengine "github.com/macielcr7/vms-gateway/internal/infra/service/vms/engine/grpc"
)

type guardedLiveEndpoint struct {
	endpointStub
	startSession func(interfaces.StartLiveInput, uint64) (grpcengine.StartLiveResult, error)
}

func (e guardedLiveEndpoint) StartLiveForSessionRaw(_ context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput, sessionID uint64) (grpcengine.StartLiveResult, error) {
	return e.startSession(in, sessionID)
}

func TestRouter_LiveBatchReusesConfirmedOwnerForFencedStarts(t *testing.T) {
	ctx := t.Context()
	rctx := requestcontext.RequestContext{}
	dvr := interfaces.DvrRuntime{ID: 99}
	const cameraCount = 16
	for _, scoped := range []bool{false, true} {
		t.Run(fmt.Sprintf("batch_router_%t", scoped), func(t *testing.T) {
			var candidateCalls, ownerCalls atomic.Int64
			conflict := &grpcengine.OwnershipConflict{OwnerAddr: "owner", OwnerEngineID: "owner", FencingToken: 7}
			candidate := guardedLiveEndpoint{
				endpointStub: endpointStub{
					ensureDvrSessionFn: func(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (grpcengine.EnsureDvrSessionResult, error) {
						candidateCalls.Add(1)
						return grpcengine.EnsureDvrSessionResult{OwnershipConflict: conflict}, nil
					},
				},
				startSession: func(_ interfaces.StartLiveInput, _ uint64) (grpcengine.StartLiveResult, error) {
					candidateCalls.Add(1)
					return grpcengine.StartLiveResult{OwnershipConflict: conflict}, nil
				},
			}
			owner := guardedLiveEndpoint{
				endpointStub: endpointStub{
					ensureDvrSessionFn: func(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (grpcengine.EnsureDvrSessionResult, error) {
						ownerCalls.Add(1)
						return grpcengine.EnsureDvrSessionResult{OK: true}, nil
					},
				},
				startSession: func(in interfaces.StartLiveInput, sessionID uint64) (grpcengine.StartLiveResult, error) {
					ownerCalls.Add(1)
					if want := 100 + in.CameraID; sessionID != want {
						return grpcengine.StartLiveResult{}, fmt.Errorf("session %d, want %d", sessionID, want)
					}
					return grpcengine.StartLiveResult{Accepted: true}, nil
				},
			}
			r := &Router{
				Directory: directoryStub{targets: []routingservice.EngineTarget{{Addr: "candidate"}}},
				Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
					switch addr {
					case "candidate":
						return candidate, nil
					case "owner":
						return owner, nil
					default:
						return nil, fmt.Errorf("unexpected address %q", addr)
					}
				}},
				RetryMax: 1,
			}

			var engine interfaces.EnginePort = r
			if scoped {
				engine = r.RouteLiveBatch(dvr.ID)
			}
			if ok, _, err := engine.EnsureDvrSession(ctx, rctx, interfaces.EnsureDvrSessionInput{Dvr: dvr}); err != nil || !ok {
				t.Fatalf("EnsureDvrSession ok=%v err=%v", ok, err)
			}

			starter := engine.(interfaces.SessionLiveStarter)
			var workers sync.WaitGroup
			for i := range cameraCount {
				cameraID := uint64(i + 1)
				workers.Go(func() {
					ok, _, _, err := starter.StartLiveForSession(ctx, rctx, interfaces.StartLiveInput{Dvr: dvr, CameraID: cameraID}, 100+cameraID)
					if err != nil || !ok {
						t.Errorf("camera %d ok=%v err=%v", cameraID, ok, err)
					}
				})
			}
			workers.Wait()

			candidateCount := int64(1 + cameraCount)
			if scoped {
				candidateCount = 1
			}
			if got := candidateCalls.Load(); got != candidateCount {
				t.Fatalf("candidate RPCs=%d want %d", got, candidateCount)
			}
			if got := ownerCalls.Load(); got != 1+cameraCount {
				t.Fatalf("owner RPCs=%d want %d", got, 1+cameraCount)
			}
			t.Logf("%d cameras used %d engine RPCs, including DVR precheck", cameraCount, candidateCalls.Load()+ownerCalls.Load())

			if scoped {
				independent := r.RouteLiveBatch(dvr.ID)
				if ok, _, err := independent.EnsureDvrSession(ctx, rctx, interfaces.EnsureDvrSessionInput{Dvr: dvr}); err != nil || !ok {
					t.Fatalf("second batch EnsureDvrSession ok=%v err=%v", ok, err)
				}
				if got := candidateCalls.Load(); got != 2 {
					t.Fatalf("independent batch inherited the owner hint, candidate calls=%d", got)
				}
			}
		})
	}
}

func TestRouter_LiveBatchInvalidatesConflictAndIgnoresLateSuccess(t *testing.T) {
	ctx := t.Context()
	rctx := requestcontext.RequestContext{}
	dvr := interfaces.DvrRuntime{ID: 9}
	ambiguous := errors.New("transport failed after dispatch")
	enteredOld := make(chan struct{})
	releaseOld := make(chan struct{})
	old := guardedLiveEndpoint{
		endpointStub: endpointStub{
			ensureDvrSessionFn: func(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (grpcengine.EnsureDvrSessionResult, error) {
				return grpcengine.EnsureDvrSessionResult{OK: true}, nil
			},
		},
		startSession: func(in interfaces.StartLiveInput, _ uint64) (grpcengine.StartLiveResult, error) {
			switch in.CameraID {
			case 1:
				close(enteredOld)
				<-releaseOld
				return grpcengine.StartLiveResult{Accepted: true}, nil
			case 2:
				return grpcengine.StartLiveResult{OwnershipConflict: &grpcengine.OwnershipConflict{OwnerAddr: "new"}}, nil
			default:
				return grpcengine.StartLiveResult{}, fmt.Errorf("camera %d went to the stale owner", in.CameraID)
			}
		},
	}
	current := guardedLiveEndpoint{
		startSession: func(in interfaces.StartLiveInput, _ uint64) (grpcengine.StartLiveResult, error) {
			if in.CameraID == 3 {
				return grpcengine.StartLiveResult{}, ambiguous
			}
			return grpcengine.StartLiveResult{Accepted: true, StreamID: "new"}, nil
		},
	}
	r := &Router{
		Directory: directoryStub{targets: []routingservice.EngineTarget{{Addr: "old"}}},
		Pool: poolStub{getFn: func(_ context.Context, addr string) (grpcengine.RawClient, error) {
			if addr == "old" {
				return old, nil
			}
			if addr == "new" {
				return current, nil
			}
			return nil, fmt.Errorf("unexpected address %q", addr)
		}},
		RetryMax: 1,
	}
	batch := r.RouteLiveBatch(dvr.ID)
	start := func(cameraID uint64) (string, error) {
		ok, _, streamID, err := batch.(interfaces.SessionLiveStarter).StartLiveForSession(ctx, rctx, interfaces.StartLiveInput{Dvr: dvr, CameraID: cameraID}, cameraID)
		if err == nil && !ok {
			err = fmt.Errorf("camera %d was rejected", cameraID)
		}
		return streamID, err
	}
	if ok, _, err := batch.EnsureDvrSession(ctx, rctx, interfaces.EnsureDvrSessionInput{Dvr: dvr}); err != nil || !ok {
		t.Fatalf("EnsureDvrSession ok=%v err=%v", ok, err)
	}
	oldResult := make(chan error, 1)
	go func() {
		_, err := start(1)
		oldResult <- err
	}()
	<-enteredOld
	streamID, err := start(2)
	close(releaseOld)
	if streamID != "new" || err != nil {
		t.Fatalf("ownership retry stream=%q err=%v", streamID, err)
	}
	if err := <-oldResult; err != nil {
		t.Fatal(err)
	}
	if _, err := start(3); !errors.Is(err, ambiguous) {
		t.Fatalf("postdispatch error=%v want %v", err, ambiguous)
	}
	if streamID, err := start(4); streamID != "new" || err != nil {
		t.Fatalf("late success restored old owner: stream=%q err=%v", streamID, err)
	}
}
