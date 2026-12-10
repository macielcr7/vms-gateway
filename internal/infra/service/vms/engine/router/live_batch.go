package router

import (
	"context"
	"sync"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type liveBatchRouter struct {
	*Router
	dvrID uint64
	owner liveBatchOwner
}

// RouteLiveBatch scopes confirmed owner reuse to the supplied DVR and batch.
func (r *Router) RouteLiveBatch(dvrID uint64) interfaces.EnginePort {
	return &liveBatchRouter{Router: r, dvrID: dvrID}
}

func (r *liveBatchRouter) ownerFor(dvrID uint64) *liveBatchOwner {
	if dvrID != r.dvrID {
		return nil
	}
	return &r.owner
}

func (r *liveBatchRouter) EnsureDvrSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
	return r.ensureDvrSession(ctx, rctx, in, r.ownerFor(in.Dvr.ID))
}

func (r *liveBatchRouter) StartLive(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
	return r.startLive(ctx, rctx, in, r.ownerFor(in.Dvr.ID))
}

func (r *liveBatchRouter) StartLiveForSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput, sessionID uint64) (bool, string, string, error) {
	return r.startLiveForSession(ctx, rctx, in, sessionID, r.ownerFor(in.Dvr.ID))
}

// liveBatchOwner is a routing hint. The engine validates ownership on every RPC.
type liveBatchOwner struct {
	mu       sync.Mutex
	target   routingservice.EngineTarget
	revision uint64
}

func (o *liveBatchOwner) current() (routingservice.EngineTarget, uint64) {
	if o == nil {
		return routingservice.EngineTarget{}, 0
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.target, o.revision
}

func (o *liveBatchOwner) confirm(revision uint64, target routingservice.EngineTarget) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if revision == o.revision && (o.target.Addr == "" || o.target.Addr == target.Addr) {
		o.target = target
	}
}

func (o *liveBatchOwner) invalidate(revision uint64, addr string) uint64 {
	if o == nil {
		return revision
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if revision != o.revision || (o.target.Addr != "" && o.target.Addr != addr) {
		return revision
	}
	// Late replies from concurrent starts must not restore the previous owner.
	o.revision++
	o.target = routingservice.EngineTarget{}
	return o.revision
}

var _ interfaces.LiveBatchRouter = (*Router)(nil)
var _ interfaces.SessionLiveStarter = (*liveBatchRouter)(nil)
