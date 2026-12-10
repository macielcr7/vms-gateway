package router

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	leaseentity "github.com/macielcr7/vms-gateway/internal/domain/entity/lease/dvr_engine_lease"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	leaserepo "github.com/macielcr7/vms-gateway/internal/domain/repository/lease/dvr_engine_lease"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	sharedmetrics "github.com/macielcr7/vms-gateway/internal/infra/service/shared/metrics"
	grpcengine "github.com/macielcr7/vms-gateway/internal/infra/service/vms/engine/grpc"
)

type clientPool interface {
	Acquire(ctx context.Context, addr string) (grpcengine.RawClient, func(), error)
	AcquireReady(ctx context.Context, addr string) (grpcengine.RawClient, func(), error)
}

type leaseLookup interface {
	GetDvrLease(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (leaseentity.Lease, error)
}

type alertPublisher interface {
	UpsertAlert(ctx context.Context, rctx requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error)
}

type mediaConversionConfigClient interface {
	UpdateMediaConversionConfig(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.MediaConversionConfigUpdateInput) (grpcengine.UpdateMediaConversionConfigResult, error)
}

type Router struct {
	Directory       routingservice.EngineDirectory
	Picker          routingservice.EnginePicker
	Pool            clientPool
	Leases          leaseLookup
	Alerts          alertPublisher
	ConflictTracker *ConflictTracker
	RetryMax        int
	Metrics         *sharedmetrics.Collector

	mediaConfigMu         sync.Mutex
	pendingMediaConfig    *interfaces.MediaConversionConfigUpdateInput
	mediaConfigGeneration uint64
	mediaConfigDelivered  map[string]struct{}
	mediaConfigRetryUntil time.Time
	mediaConfigRetrying   bool
}

const (
	conflictAlertTimeout               = 100 * time.Millisecond
	mediaConversionConfigRetryInterval = 10 * time.Second
	mediaConversionConfigRetryTimeout  = 5 * time.Second
	mediaConversionConfigRetryWindow   = 5 * time.Minute
)

func New(directory routingservice.EngineDirectory, pool clientPool, leases leaserepo.Repository, alerts alertrepo.Repository, retryMax int, collector *sharedmetrics.Collector, conflictTracker *ConflictTracker) *Router {
	return &Router{
		Directory:       directory,
		Picker:          routingservice.EnginePicker{},
		Pool:            pool,
		Leases:          leases,
		Alerts:          alerts,
		ConflictTracker: conflictTracker,
		RetryMax:        retryMax,
		Metrics:         collector,
	}
}

func (r *Router) EnsureDvrSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
	return r.ensureDvrSession(ctx, rctx, in, nil)
}

func (r *Router) ensureDvrSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput, owner *liveBatchOwner) (bool, interfaces.DvrSessionCheck, error) {
	resp, err := callOwnedEngine(r, ctx, rctx, "ensure_dvr_session", in.Dvr.ID, owner,
		func(client grpcengine.RawClient) (grpcengine.EnsureDvrSessionResult, error) {
			return client.EnsureDvrSessionRaw(ctx, rctx, in)
		},
		func(result grpcengine.EnsureDvrSessionResult) (bool, *grpcengine.OwnershipConflict) {
			return result.OK, result.OwnershipConflict
		})
	return resp.OK, interfaces.DvrSessionCheck{Message: resp.Message, SDKError: resp.SDKError, ErrorDetail: resp.ErrorDetail}, err
}

func (r *Router) StartLive(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
	return r.startLive(ctx, rctx, in, nil)
}

func (r *Router) startLive(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput, owner *liveBatchOwner) (bool, string, string, error) {
	resp, err := callOwnedEngine(r, ctx, rctx, "start_live", in.Dvr.ID, owner,
		func(client grpcengine.RawClient) (grpcengine.StartLiveResult, error) {
			return client.StartLiveRaw(ctx, rctx, in)
		}, liveOutcome)
	return resp.Accepted, resp.Message, resp.StreamID, err
}

// StartLiveForSession preserves owner routing while failing closed on old engines.
func (r *Router) StartLiveForSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput, sessionID uint64) (bool, string, string, error) {
	return r.startLiveForSession(ctx, rctx, in, sessionID, nil)
}

func (r *Router) startLiveForSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput, sessionID uint64, owner *liveBatchOwner) (bool, string, string, error) {
	resp, err := callOwnedEngine(r, ctx, rctx, "start_live_for_session", in.Dvr.ID, owner,
		func(client grpcengine.RawClient) (grpcengine.StartLiveResult, error) {
			guarded, ok := client.(interface {
				StartLiveForSessionRaw(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput, uint64) (grpcengine.StartLiveResult, error)
			})
			if !ok {
				return grpcengine.StartLiveResult{}, interfaces.ErrUnavailable
			}
			return guarded.StartLiveForSessionRaw(ctx, rctx, in, sessionID)
		}, liveOutcome)
	return resp.Accepted, resp.Message, resp.StreamID, err
}

func liveOutcome(result grpcengine.StartLiveResult) (bool, *grpcengine.OwnershipConflict) {
	return result.Accepted, result.OwnershipConflict
}

func (r *Router) DiscoverDvrCatalog(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
	resp, err := callOwnedEngine(r, ctx, rctx, "discover_dvr_catalog", in.Dvr.ID, nil,
		func(client grpcengine.RawClient) (grpcengine.DiscoverDvrCatalogResult, error) {
			return client.DiscoverDvrCatalogRaw(ctx, rctx, in)
		},
		func(result grpcengine.DiscoverDvrCatalogResult) (bool, *grpcengine.OwnershipConflict) {
			return result.OK, result.OwnershipConflict
		})
	return resp.OK, resp.Snapshot, resp.Message, err
}

func (r *Router) StopLive(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (bool, string, error) {
	addr, err := r.resolveStopAddr(ctx, rctx, in.DvrID)
	if err != nil {
		r.observeRoute("stop_live", "resolve_error")
		return false, "", err
	}
	client, release, err := r.Pool.Acquire(ctx, addr)
	if err != nil {
		r.observeRoute("stop_live", "client_error")
		return false, "", err
	}
	defer release()
	resp, err := client.StopLiveRaw(ctx, rctx, in)
	if err != nil {
		r.observeRoute("stop_live", "rpc_error")
		return false, "", err
	}
	r.observeAccepted("stop_live", resp.Stopped)
	return resp.Stopped, resp.Message, nil
}

// StopLiveIfIdle refuses to fall back to an unguarded stop on older engines.
func (r *Router) StopLiveIfIdle(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (bool, string, error) {
	addr, err := r.resolveStopAddr(ctx, rctx, in.DvrID)
	if err != nil {
		return false, "", err
	}
	client, release, err := r.Pool.Acquire(ctx, addr)
	if err != nil {
		return false, "", err
	}
	defer release()
	guarded, ok := client.(interfaces.IdleLiveStopper)
	if !ok {
		return false, "", interfaces.ErrUnavailable
	}
	stopped, message, err := guarded.StopLiveIfIdle(ctx, rctx, in)
	if err != nil {
		r.observeRoute("stop_live_if_idle", "rpc_error")
		return false, "", err
	}
	r.observeAccepted("stop_live_if_idle", stopped)
	return stopped, message, nil
}

func (r *Router) StartRecord(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartRecordInput) (bool, string, uint64, error) {
	resp, err := callOwnedEngine(r, ctx, rctx, "start_record", in.Dvr.ID, nil,
		func(client grpcengine.RawClient) (grpcengine.StartRecordResult, error) {
			return client.StartRecordRaw(ctx, rctx, in)
		},
		func(result grpcengine.StartRecordResult) (bool, *grpcengine.OwnershipConflict) {
			return result.Accepted, result.OwnershipConflict
		})
	return resp.Accepted, resp.Message, resp.RecordingID, err
}

func (r *Router) DownloadReplay(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DownloadReplayInput) (bool, string, uint64, error) {
	resp, err := callOwnedEngine(r, ctx, rctx, "download_replay", in.Dvr.ID, nil,
		func(client grpcengine.RawClient) (grpcengine.DownloadReplayResult, error) {
			return client.DownloadReplayRaw(ctx, rctx, in)
		},
		func(result grpcengine.DownloadReplayResult) (bool, *grpcengine.OwnershipConflict) {
			return result.Accepted, result.OwnershipConflict
		})
	return resp.Accepted, resp.Message, resp.ReplaySessionID, err
}

func (r *Router) NotifyMediaConversionConfig(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.MediaConversionConfigUpdateInput) error {
	if r.Directory == nil {
		return nil
	}
	generation := r.rememberPendingMediaConversionConfig(in)

	targets, err := r.Directory.ListReady(ctx)
	if err != nil {
		r.schedulePendingMediaConversionConfigRetry()
		return err
	}
	if len(targets) == 0 {
		r.schedulePendingMediaConversionConfigRetry()
		return fmt.Errorf("failed to push media conversion config to engines: no ready engines")
	}

	result := r.pushMediaConversionConfigToTargets(ctx, rctx, targets, in)
	r.markMediaConversionConfigDelivered(generation, result.delivered)
	if len(result.failures) > 0 {
		r.schedulePendingMediaConversionConfigRetry()
		if len(result.failures) < len(targets) {
			slog.Warn(
				"media conversion config push partially failed",
				"event", "GATEWAY_ENGINE_MEDIA_CONVERSION_CONFIG_PUSH_PARTIAL",
				"failures", strings.Join(result.failures, "; "),
			)
		}
		return fmt.Errorf("failed to push media conversion config to engines: %s", strings.Join(result.failures, "; "))
	}
	r.schedulePendingMediaConversionConfigRetry()
	return nil
}

type mediaConversionConfigPushResult struct {
	failures  []string
	delivered []string
}

func (r *Router) pushMediaConversionConfigToTargets(ctx context.Context, rctx requestcontext.RequestContext, targets []routingservice.EngineTarget, in interfaces.MediaConversionConfigUpdateInput) mediaConversionConfigPushResult {
	failures := make([]string, 0)
	delivered := make([]string, 0, len(targets))
	for _, target := range targets {
		client, release, err := r.Pool.Acquire(ctx, target.Addr)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", target.Addr, err))
			continue
		}
		result, err := dispatchEngine(client, release, func(client grpcengine.RawClient) (grpcengine.UpdateMediaConversionConfigResult, error) {
			updater, ok := client.(mediaConversionConfigClient)
			if !ok {
				return grpcengine.UpdateMediaConversionConfigResult{}, errors.New("media conversion config rpc unsupported")
			}
			return updater.UpdateMediaConversionConfig(ctx, rctx, in)
		})
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", target.Addr, err))
			continue
		}
		if !result.Applied {
			message := strings.TrimSpace(result.Message)
			if message == "" {
				message = "not_applied"
			}
			failures = append(failures, fmt.Sprintf("%s: %s", target.Addr, message))
			continue
		}
		slog.Info(
			"media conversion config pushed to engine",
			"event", "GATEWAY_ENGINE_MEDIA_CONVERSION_CONFIG_PUSHED",
			"engine_id", target.EngineID,
			"engine_addr", target.Addr,
			"auto_conversion_enabled", in.AutoConversionEnabled,
		)
		delivered = append(delivered, target.Addr)
	}
	return mediaConversionConfigPushResult{failures: failures, delivered: delivered}
}

func (r *Router) rememberPendingMediaConversionConfig(in interfaces.MediaConversionConfigUpdateInput) uint64 {
	r.mediaConfigMu.Lock()
	defer r.mediaConfigMu.Unlock()
	copy := in
	r.mediaConfigGeneration++
	r.pendingMediaConfig = &copy
	r.mediaConfigDelivered = make(map[string]struct{})
	r.mediaConfigRetryUntil = time.Now().Add(mediaConversionConfigRetryWindow)
	return r.mediaConfigGeneration
}

func (r *Router) clearPendingMediaConversionConfigLocked() {
	r.pendingMediaConfig = nil
	r.mediaConfigDelivered = nil
	r.mediaConfigRetryUntil = time.Time{}
}

func (r *Router) markMediaConversionConfigDelivered(generation uint64, addrs []string) {
	if len(addrs) == 0 {
		return
	}
	r.mediaConfigMu.Lock()
	defer r.mediaConfigMu.Unlock()
	if r.pendingMediaConfig == nil || r.mediaConfigGeneration != generation {
		return
	}
	if r.mediaConfigDelivered == nil {
		r.mediaConfigDelivered = make(map[string]struct{}, len(addrs))
	}
	for _, addr := range addrs {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		r.mediaConfigDelivered[addr] = struct{}{}
	}
}

func (r *Router) pendingMediaConversionConfig() (interfaces.MediaConversionConfigUpdateInput, bool) {
	in, _, _, ok := r.pendingMediaConversionConfigSnapshot()
	return in, ok
}

func (r *Router) pendingMediaConversionConfigSnapshot() (interfaces.MediaConversionConfigUpdateInput, uint64, time.Time, bool) {
	r.mediaConfigMu.Lock()
	defer r.mediaConfigMu.Unlock()
	if r.pendingMediaConfig == nil {
		return interfaces.MediaConversionConfigUpdateInput{}, 0, time.Time{}, false
	}
	if !r.mediaConfigRetryUntil.IsZero() && time.Now().After(r.mediaConfigRetryUntil) {
		r.clearPendingMediaConversionConfigLocked()
		return interfaces.MediaConversionConfigUpdateInput{}, 0, time.Time{}, false
	}
	return *r.pendingMediaConfig, r.mediaConfigGeneration, r.mediaConfigRetryUntil, true
}

func (r *Router) pendingMediaConversionConfigTargets(generation uint64, targets []routingservice.EngineTarget) ([]routingservice.EngineTarget, bool) {
	r.mediaConfigMu.Lock()
	defer r.mediaConfigMu.Unlock()
	if r.pendingMediaConfig == nil || r.mediaConfigGeneration != generation {
		return nil, false
	}
	if !r.mediaConfigRetryUntil.IsZero() && time.Now().After(r.mediaConfigRetryUntil) {
		r.clearPendingMediaConversionConfigLocked()
		return nil, false
	}
	filtered := make([]routingservice.EngineTarget, 0, len(targets))
	seen := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		addr := strings.TrimSpace(target.Addr)
		if addr == "" {
			continue
		}
		if _, ok := seen[addr]; ok {
			continue
		}
		seen[addr] = struct{}{}
		if _, delivered := r.mediaConfigDelivered[addr]; delivered {
			continue
		}
		filtered = append(filtered, target)
	}
	return filtered, true
}

func (r *Router) schedulePendingMediaConversionConfigRetry() {
	if r.Directory == nil {
		return
	}
	r.mediaConfigMu.Lock()
	if r.pendingMediaConfig == nil || r.mediaConfigRetrying {
		r.mediaConfigMu.Unlock()
		return
	}
	if !r.mediaConfigRetryUntil.IsZero() && time.Now().After(r.mediaConfigRetryUntil) {
		r.clearPendingMediaConversionConfigLocked()
		r.mediaConfigMu.Unlock()
		return
	}
	r.mediaConfigRetrying = true
	r.mediaConfigMu.Unlock()

	go r.retryPendingMediaConversionConfigLoop()
}

func (r *Router) retryPendingMediaConversionConfigLoop() {
	defer func() {
		r.mediaConfigMu.Lock()
		r.mediaConfigRetrying = false
		shouldRetry := r.pendingMediaConfig != nil
		r.mediaConfigMu.Unlock()
		if shouldRetry {
			r.schedulePendingMediaConversionConfigRetry()
		}
	}()

	for {
		time.Sleep(mediaConversionConfigRetryInterval)

		in, generation, _, ok := r.pendingMediaConversionConfigSnapshot()
		if !ok {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), mediaConversionConfigRetryTimeout)
		targets, err := r.Directory.ListReady(ctx)
		if err != nil {
			cancel()
			slog.Warn(
				"media conversion config retry could not list ready engines",
				"event", "GATEWAY_ENGINE_MEDIA_CONVERSION_CONFIG_RETRY_LIST_FAILED",
				"error", err,
			)
			continue
		}
		r.setEnginesReady(len(targets))
		if len(targets) == 0 {
			cancel()
			continue
		}

		targets, ok = r.pendingMediaConversionConfigTargets(generation, targets)
		if !ok {
			cancel()
			return
		}
		if len(targets) == 0 {
			cancel()
			continue
		}

		result := r.pushMediaConversionConfigToTargets(ctx, requestcontext.RequestContext{}, targets, in)
		cancel()
		r.markMediaConversionConfigDelivered(generation, result.delivered)
		if len(result.failures) == 0 {
			continue
		}
		slog.Warn(
			"media conversion config retry failed",
			"event", "GATEWAY_ENGINE_MEDIA_CONVERSION_CONFIG_RETRY_FAILED",
			"failures", strings.Join(result.failures, "; "),
		)
	}
}

func (r *Router) retryAddr(ctx context.Context, rctx requestcontext.RequestContext, currentAddr string, dvrID uint64, conflict *grpcengine.OwnershipConflict) string {
	if r.RetryMax <= 0 || conflict == nil {
		return ""
	}
	if addr := strings.TrimSpace(conflict.OwnerAddr); addr != "" && addr != currentAddr {
		return addr
	}
	if r.Leases == nil {
		return ""
	}
	lease, err := r.Leases.GetDvrLease(ctx, rctx, dvrID)
	if err != nil || lease.Expired {
		return ""
	}
	addr := strings.TrimSpace(lease.OwnerAddr)
	if addr == "" || addr == currentAddr {
		return ""
	}
	return addr
}

func (r *Router) resolveStopAddr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (string, error) {
	if r.Leases != nil {
		lease, err := r.Leases.GetDvrLease(ctx, rctx, dvrID)
		if err == nil && !lease.Expired {
			if addr := strings.TrimSpace(lease.OwnerAddr); addr != "" {
				return addr, nil
			}
		}
	}
	target, err := r.pickTarget(ctx, dvrID)
	if err != nil {
		return "", err
	}
	return target.Addr, nil
}

func (r *Router) observeAccepted(operation string, accepted bool) {
	if accepted {
		r.observeRoute(operation, "accepted")
		return
	}
	r.observeRoute(operation, "rejected")
}

func (r *Router) observeRoute(operation, result string) {
	if r.Metrics != nil {
		r.Metrics.ObserveEngineRoute(operation, result)
	}
}

func (r *Router) observeRouteRetry(operation string) {
	if r.Metrics != nil {
		r.Metrics.ObserveEngineRouteRetry(operation)
	}
}

func (r *Router) observeOwnershipConflict(operation string) {
	if r.Metrics != nil {
		r.Metrics.ObserveEngineOwnershipConflict(operation)
	}
}

func (r *Router) setEnginesReady(count int) {
	if r.Metrics != nil {
		r.Metrics.SetEnginesReady(count)
	}
}

func (r *Router) logRouteSelected(operation string, rctx requestcontext.RequestContext, dvrID uint64, target routingservice.EngineTarget) {
	normalized := rctx.Normalize()
	slog.Info(
		"operation routed to engine candidate",
		"event", "GATEWAY_ENGINE_ROUTE_SELECTED",
		"operation", operation,
		"correlation_id", normalized.CorrelationID,
		"dvr_id", dvrID,
		"route_candidate", target.Addr,
		"engine_id", target.EngineID,
	)
}

func (r *Router) logRouteRetry(operation string, rctx requestcontext.RequestContext, dvrID uint64, fromAddr, retryAddr string, conflict *grpcengine.OwnershipConflict) {
	normalized := rctx.Normalize()
	ownerEngineID := ""
	fencingToken := uint64(0)
	leaseStatus := "ownership_conflict"
	if conflict != nil {
		ownerEngineID = conflict.OwnerEngineID
		fencingToken = conflict.FencingToken
	}

	slog.Warn(
		"retrying engine route after ownership conflict",
		"event", "GATEWAY_ENGINE_ROUTE_RETRY",
		"operation", operation,
		"correlation_id", normalized.CorrelationID,
		"dvr_id", dvrID,
		"route_candidate", fromAddr,
		"route_retry", retryAddr,
		"owner_engine_id", ownerEngineID,
		"lease_status", leaseStatus,
		"fencing_token", fencingToken,
	)
}

func (r *Router) logPreDispatchRetry(operation string, dvrID uint64, fromAddr, retryAddr string, reason error) {
	slog.Warn(
		"trying another engine candidate before RPC dispatch",
		"event", "GATEWAY_ENGINE_ROUTE_PREFLIGHT_RETRY",
		"operation", operation,
		"dvr_id", dvrID,
		"route_candidate", fromAddr,
		"route_retry", retryAddr,
		"reason", reason,
	)
}

func (r *Router) handleOwnershipConflict(ctx context.Context, rctx requestcontext.RequestContext, operation string, dvrID uint64, conflict *grpcengine.OwnershipConflict) {
	if conflict == nil {
		return
	}

	r.observeOwnershipConflict(operation)
	if r.Alerts == nil || r.ConflictTracker == nil || dvrID == 0 {
		return
	}

	triggered, count := r.ConflictTracker.Record(dvrID)
	if !triggered {
		return
	}

	resourceType := "dvr"
	resourceID := dvrID
	message := fmt.Sprintf(
		"gateway observed repeated ownership conflicts for DVR %d: pelo menos %d conflitos na janela durante %s",
		dvrID,
		count,
		operation,
	)
	if conflict.OwnerEngineID != "" {
		message = fmt.Sprintf("%s (owner=%s)", message, conflict.OwnerEngineID)
	}

	alertCtx, cancel := context.WithTimeout(ctx, conflictAlertTimeout)
	defer cancel()
	_, _, err := r.Alerts.UpsertAlert(alertCtx, rctx, alertrepo.UpsertInput{
		AlertType:    "LEASE_CONFLICT_STORM",
		Severity:     alertentity.SeverityMedium,
		Title:        "Lease conflict storm",
		Message:      message,
		Source:       "vms-gateway",
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
	if err != nil {
		slog.Warn(
			"failed to upsert lease conflict storm alert",
			"event", "GATEWAY_ENGINE_CONFLICT_ALERT_FAILED",
			"operation", operation,
			"dvr_id", dvrID,
			"error", err,
		)
	}
}

var _ interfaces.EnginePort = (*Router)(nil)
var _ interfaces.MediaConversionConfigNotifier = (*Router)(nil)
