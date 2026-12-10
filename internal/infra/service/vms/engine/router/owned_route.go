package router

import (
	"context"
	"fmt"

	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcengine "github.com/macielcr7/vms-gateway/internal/infra/service/vms/engine/grpc"
)

type openEngineRoute struct {
	target   routingservice.EngineTarget
	client   grpcengine.RawClient
	release  func()
	revision uint64
}

// callOwnedEngine only advances before dispatch or after an explicit ownership conflict.
func callOwnedEngine[T any](
	r *Router,
	ctx context.Context,
	rctx requestcontext.RequestContext,
	operation string,
	dvrID uint64,
	owner *liveBatchOwner,
	call func(grpcengine.RawClient) (T, error),
	outcome func(T) (bool, *grpcengine.OwnershipConflict),
) (T, error) {
	var zero T
	route, err := r.openRoute(ctx, operation, dvrID, owner)
	if err != nil {
		r.observeRoute(operation, "preflight_error")
		return zero, err
	}
	r.logRouteSelected(operation, rctx, dvrID, route.target)

	resp, err := dispatchEngine(route.client, route.release, call)
	if err != nil {
		r.observeRoute(operation, "rpc_error")
		return zero, err
	}
	accepted, conflict := outcome(resp)
	if conflict != nil {
		route.revision = owner.invalidate(route.revision, route.target.Addr)
		r.handleOwnershipConflict(ctx, rctx, operation, dvrID, conflict)
		if addr := r.retryAddr(ctx, rctx, route.target.Addr, dvrID, conflict); addr != "" {
			r.observeRouteRetry(operation)
			r.logRouteRetry(operation, rctx, dvrID, route.target.Addr, addr, conflict)
			client, release, err := r.Pool.Acquire(ctx, addr)
			if err != nil {
				r.observeRoute(operation, "retry_client_error")
				return zero, err
			}

			route.target = routingservice.EngineTarget{Addr: addr}
			if addr == conflict.OwnerAddr {
				route.target.EngineID = conflict.OwnerEngineID
			}
			resp, err = dispatchEngine(client, release, call)
			if err != nil {
				r.observeRoute(operation, "retry_rpc_error")
				return zero, err
			}
			accepted, conflict = outcome(resp)
			if conflict != nil {
				owner.invalidate(route.revision, addr)
				r.handleOwnershipConflict(ctx, rctx, operation, dvrID, conflict)
			}
		}
	}
	if accepted && conflict == nil {
		owner.confirm(route.revision, route.target)
	}
	r.observeAccepted(operation, accepted)
	return resp, nil
}

func dispatchEngine[T any](client grpcengine.RawClient, release func(), call func(grpcengine.RawClient) (T, error)) (T, error) {
	defer release()
	return call(client)
}

func (r *Router) readySnapshot(ctx context.Context) (*routingservice.EngineSnapshot, error) {
	snapshot, err := routingservice.ReadySnapshot(ctx, r.Directory)
	if err != nil {
		r.setEnginesReady(0)
		return nil, err
	}
	r.setEnginesReady(snapshot.Len())
	return snapshot, nil
}

func (r *Router) pickTarget(ctx context.Context, dvrID uint64) (routingservice.EngineTarget, error) {
	snapshot, err := r.readySnapshot(ctx)
	if err != nil {
		return routingservice.EngineTarget{}, err
	}
	return r.Picker.PickSnapshot(dvrID, snapshot)
}

func (r *Router) openRoute(ctx context.Context, operation string, dvrID uint64, owner *liveBatchOwner) (openEngineRoute, error) {
	hint, revision := owner.current()
	retryLimit := max(0, r.RetryMax)
	var firstErr, previousErr error
	var previousAddr string
	attempted := 0

	try := func(target routingservice.EngineTarget) (openEngineRoute, bool) {
		if attempted > 0 {
			r.observeRouteRetry(operation)
			r.logPreDispatchRetry(operation, dvrID, previousAddr, target.Addr, previousErr)
		}
		attempted++
		client, release, err := r.Pool.AcquireReady(ctx, target.Addr)
		if err == nil {
			return openEngineRoute{target: target, client: client, release: release, revision: revision}, true
		}
		previousErr = err
		previousAddr = target.Addr
		if firstErr == nil {
			firstErr = err
		}
		return openEngineRoute{}, false
	}
	canAdvance := func() bool { return attempted <= retryLimit && ctx.Err() == nil }
	failed := func() (openEngineRoute, error) {
		if err := ctx.Err(); err != nil {
			return openEngineRoute{}, err
		}
		return openEngineRoute{}, fmt.Errorf("engine candidate preflight failed before RPC dispatch: %w", firstErr)
	}

	if hint.Addr != "" {
		if route, ok := try(hint); ok {
			return route, nil
		}
		revision = owner.invalidate(revision, hint.Addr)
		if !canAdvance() {
			return failed()
		}
	}

	snapshot, err := r.readySnapshot(ctx)
	if err != nil {
		return openEngineRoute{}, err
	}
	selected, err := r.Picker.PickSnapshot(dvrID, snapshot)
	if err != nil {
		return openEngineRoute{}, err
	}
	if hint.Addr == "" || selected.Addr != hint.Addr {
		if route, ok := try(selected); ok {
			return route, nil
		}
	}
	if !canAdvance() {
		return failed()
	}

	seen := map[string]struct{}{selected.Addr: {}}
	if hint.Addr != "" {
		seen[hint.Addr] = struct{}{}
	}
	for i := 0; i < snapshot.Len() && canAdvance(); i++ {
		candidate := snapshot.Target(i)
		if _, exists := seen[candidate.Addr]; exists {
			continue
		}
		seen[candidate.Addr] = struct{}{}
		if route, ok := try(candidate); ok {
			return route, nil
		}
	}
	return failed()
}
