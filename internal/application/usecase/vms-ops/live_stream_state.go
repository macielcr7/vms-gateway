package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
)

func normalizeSessionStreamType(session livestreamsessionentity.LiveStreamSession, fallback camera.StreamType) camera.StreamType {
	if session.EffectiveStreamType == camera.StreamTypeMain || session.EffectiveStreamType == camera.StreamTypeSub {
		return session.EffectiveStreamType
	}
	if session.RequestedStreamType == camera.StreamTypeMain || session.RequestedStreamType == camera.StreamTypeSub {
		return session.RequestedStreamType
	}
	if fallback == camera.StreamTypeSub {
		return camera.StreamTypeSub
	}
	return camera.StreamTypeMain
}

func explicitSessionStreamType(session livestreamsessionentity.LiveStreamSession) (camera.StreamType, bool) {
	if session.EffectiveStreamType == camera.StreamTypeMain || session.EffectiveStreamType == camera.StreamTypeSub {
		return session.EffectiveStreamType, true
	}
	if session.RequestedStreamType == camera.StreamTypeMain || session.RequestedStreamType == camera.StreamTypeSub {
		return session.RequestedStreamType, true
	}
	return "", false
}

func (u Usecase) persistLiveSessionStreamState(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, requested, effective camera.StreamType, reason string) (livestreamsessionentity.LiveStreamSession, error) {
	return u.LiveStreamSessions.UpdateLiveStreamSessionStreamState(ctx, rctx, sessionID, livestreamsessionrepo.StreamStatePatch{
		RequestedStreamType: requested,
		EffectiveStreamType: effective,
		Reason:              reason,
		SwitchedAt:          u.nowUTC(),
	})
}

func mergeLiveStreamSessionState(base, updated livestreamsessionentity.LiveStreamSession) livestreamsessionentity.LiveStreamSession {
	if updated.ID == 0 {
		return base
	}
	if updated.DvrID == 0 {
		updated.DvrID = base.DvrID
	}
	if updated.CameraID == 0 {
		updated.CameraID = base.CameraID
	}
	if updated.UserID == 0 {
		updated.UserID = base.UserID
	}
	if updated.StreamID == "" {
		updated.StreamID = base.StreamID
	}
	if updated.ExpiresAt.IsZero() {
		updated.ExpiresAt = base.ExpiresAt
	}
	return updated
}

func (u Usecase) observeLiveStreamSwitch(reason string, from, to camera.StreamType, status string) {
	if u.LiveStreamObserver == nil {
		return
	}
	u.LiveStreamObserver.ObserveLiveStreamSwitch(reason, string(from), string(to), status)
}

func (u Usecase) setLiveStreamEffectiveType(session livestreamsessionentity.LiveStreamSession, streamType camera.StreamType) {
	if u.LiveStreamObserver == nil || session.CameraID == 0 || session.DvrID == 0 {
		return
	}
	u.LiveStreamObserver.SetLiveStreamEffectiveType(session.CameraID, session.DvrID, string(streamType))
}

func (u Usecase) activeEffectiveStreamTypeForCamera(ctx context.Context, rctx requestcontext.RequestContext, cam camera.Camera) (camera.StreamType, bool, error) {
	const perPage uint32 = 100
	for page := uint32(1); ; page++ {
		sessions, meta, err := u.LiveStreamSessions.ListLiveStreamSessions(ctx, rctx, pagination.Pagination{Page: page, PerPage: perPage}, livestreamsessionrepo.ListFilter{
			CameraID:   cam.ID,
			OnlyActive: true,
		})
		if err != nil {
			return "", false, err
		}
		if len(sessions) == 0 {
			break
		}
		for _, session := range sessions {
			effective, ok := explicitSessionStreamType(session)
			if ok {
				return effective, true, nil
			}
		}
		if len(sessions) < int(perPage) || (meta.Total > 0 && uint64(page)*uint64(perPage) >= meta.Total) {
			break
		}
	}
	return "", false, nil
}

func (u Usecase) updateActiveLiveSessionsStreamState(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, primarySessionID uint64, requested, effective camera.StreamType, reason string) (livestreamsessionentity.LiveStreamSession, error) {
	var primary livestreamsessionentity.LiveStreamSession
	const perPage uint32 = 100
	for page := uint32(1); ; page++ {
		sessions, meta, err := u.LiveStreamSessions.ListLiveStreamSessions(ctx, rctx, pagination.Pagination{Page: page, PerPage: perPage}, livestreamsessionrepo.ListFilter{
			CameraID:   cameraID,
			OnlyActive: true,
		})
		if err != nil {
			return livestreamsessionentity.LiveStreamSession{}, err
		}
		if len(sessions) == 0 {
			break
		}

		for _, session := range sessions {
			updated, updateErr := u.persistLiveSessionStreamState(ctx, rctx, session.ID, requested, effective, reason)
			if updateErr != nil {
				return livestreamsessionentity.LiveStreamSession{}, updateErr
			}
			updated = mergeLiveStreamSessionState(session, updated)
			u.setLiveStreamEffectiveType(updated, effective)
			if updated.ID == primarySessionID {
				primary = updated
			} else if primary.ID == 0 {
				primary = updated
			}
		}

		if len(sessions) < int(perPage) || (meta.Total > 0 && uint64(page)*uint64(perPage) >= meta.Total) {
			break
		}
	}
	return primary, nil
}
