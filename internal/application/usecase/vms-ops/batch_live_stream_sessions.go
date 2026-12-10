package vmsops

import (
	"context"
	"errors"
	"sync"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

type BatchHeartbeatStreamSessionItem struct {
	SessionID uint64
	StreamID  *string
}

type BatchHeartbeatStreamSessionResult struct {
	Status  string
	Message string
	Session livestreamsessionentity.LiveStreamSession
}

type BatchStopStreamSessionResult struct {
	Status  string
	Message string
	Output  StopStreamSessionOutput
}

func (u Usecase) BatchHeartbeatStreamSessions(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	items []BatchHeartbeatStreamSessionItem,
) (map[uint64]BatchHeartbeatStreamSessionResult, error) {
	if u.LiveStreamSessions == nil {
		return nil, interfaces.ErrUnavailable
	}
	if err := validateBatchSize(len(items)); err != nil {
		return nil, err
	}
	unique := make([]BatchHeartbeatStreamSessionItem, 0, len(items))
	seen := make(map[uint64]*string, len(items))
	for _, item := range items {
		if previous, ok := seen[item.SessionID]; ok {
			if (previous == nil) != (item.StreamID == nil) || (previous != nil && *previous != *item.StreamID) {
				return nil, interfaces.ErrInvalidArgument
			}
			continue
		}
		seen[item.SessionID] = item.StreamID
		unique = append(unique, item)
	}
	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	out := make(map[uint64]BatchHeartbeatStreamSessionResult, len(items))
	var mu sync.Mutex
	runBatch(unique, u.BatchWorkers, func(item BatchHeartbeatStreamSessionItem) {
		session, err := u.HeartbeatStreamSession(ctx, rctx, item.SessionID, item.StreamID)
		result := BatchHeartbeatStreamSessionResult{
			Status:  "ok",
			Session: session,
		}
		if err != nil {
			result.Status = "error"
			result.Message = normalizeBatchStreamError(err)
		}

		mu.Lock()
		out[item.SessionID] = result
		mu.Unlock()
	})
	return out, nil
}

func (u Usecase) BatchStopStreamSessions(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	sessionIDs []uint64,
) (map[uint64]BatchStopStreamSessionResult, error) {
	if u.LiveStreamSessions == nil || u.Cameras == nil || u.Engine == nil {
		return nil, interfaces.ErrUnavailable
	}
	if err := validateBatchSize(len(sessionIDs)); err != nil {
		return nil, err
	}
	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	out := make(map[uint64]BatchStopStreamSessionResult, len(sessionIDs))
	var mu sync.Mutex
	runBatch(uniqueIDs(sessionIDs), u.BatchWorkers, func(sessionID uint64) {
		item, err := u.StopStreamSession(ctx, rctx, sessionID)
		result := BatchStopStreamSessionResult{
			Status: "ok",
			Output: item,
		}
		if err != nil {
			result.Status = "error"
			result.Message = normalizeBatchStreamError(err)
		}

		mu.Lock()
		out[sessionID] = result
		mu.Unlock()
	})
	return out, nil
}

func normalizeBatchStreamError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, interfaces.ErrNotFound):
		return "not_found"
	case errors.Is(err, interfaces.ErrUnavailable):
		return "unavailable"
	default:
		return err.Error()
	}
}
