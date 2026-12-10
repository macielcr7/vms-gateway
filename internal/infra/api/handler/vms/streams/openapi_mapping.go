package streams

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func (h Handler) withLiveStartPlayerURLs(r *http.Request, dvrID uint64, body any) (openapi.BatchOperationResponse, *middleware.HTTPError) {
	out, initial := body.(openapi.BatchOperationResponse)
	if !initial {
		cached, ok := body.(json.RawMessage)
		if !ok || json.Unmarshal(cached, &out) != nil {
			return out, &middleware.HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "cached live start result is unavailable"}
		}
	}

	for key, result := range out.Results {
		if result.Status != "started" || result.SessionId == nil {
			continue
		}
		cameraID, err := strconv.ParseUint(key, 10, 64)
		if err != nil {
			return openapi.BatchOperationResponse{}, &middleware.HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "cached live start result is unavailable"}
		}
		session := livestreamsessionentity.LiveStreamSession{ID: uint64(*result.SessionId), CameraID: cameraID}
		if result.StreamId != nil {
			session.StreamID = *result.StreamId
		}
		if !initial {
			current, err := h.ctx.Deps.VmsUC.GetLiveStreamSession(r.Context(), middleware.RequestContext(r), session.ID)
			if err != nil {
				return openapi.BatchOperationResponse{}, middleware.MapError(err)
			}
			if current.DvrID != dvrID || current.CameraID != cameraID || current.UserID != middleware.UserID(r) {
				return openapi.BatchOperationResponse{}, middleware.MapError(interfaces.ErrNotFound)
			}
			if !current.ExpiresAt.IsZero() && !current.ExpiresAt.After(time.Now().UTC()) {
				return openapi.BatchOperationResponse{}, &middleware.HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "live session expired"}
			}
			session = current
			if current.StreamID != "" {
				result.StreamId = &current.StreamID
			}
			if current.EffectiveStreamType != "" {
				effective := openapi.CameraOperationResultEffectiveStreamType(current.EffectiveStreamType)
				result.EffectiveStreamType = &effective
			}
		}

		player := h.resolveLivePlayer(r, session)
		kind := openapi.CameraOperationResultPlayerKind(player.kind)
		result.PlayerKind = &kind
		if player.playerURL != "" {
			result.PlayerUrl = &player.playerURL
		}
		if player.wsURL != "" {
			result.WsUrl = &player.wsURL
		}
		if player.rtspURL != "" {
			result.RtspUrl = &player.rtspURL
		}
		out.Results[key] = result
	}

	return out, nil
}

func (h Handler) mapOpenAPILiveStreamSession(r *http.Request, in livestreamsessionentity.LiveStreamSession) openapi.LiveStreamSession {
	out := openapi.LiveStreamSession{
		CameraId:  int64(in.CameraID),
		DvrId:     int64(in.DvrID),
		ExpiresAt: in.ExpiresAt,
		SessionId: int64(in.ID),
	}
	if in.UserID != 0 {
		userID := int64(in.UserID)
		out.UserId = &userID
	}
	if in.StreamID != "" {
		streamID := in.StreamID
		out.StreamId = &streamID
	}
	if in.RequestedStreamType != "" {
		requested := openapi.LiveStreamSessionRequestedStreamType(in.RequestedStreamType)
		out.RequestedStreamType = &requested
	}
	if in.EffectiveStreamType != "" {
		effective := openapi.LiveStreamSessionEffectiveStreamType(in.EffectiveStreamType)
		out.EffectiveStreamType = &effective
	}
	if in.StreamSwitchReason != "" {
		reason := in.StreamSwitchReason
		out.StreamSwitchReason = &reason
	}
	if !in.StreamSwitchedAt.IsZero() {
		switchedAt := in.StreamSwitchedAt
		out.StreamSwitchedAt = &switchedAt
	}
	player := h.resolveLivePlayer(r, in)
	kind := openapi.LiveStreamSessionPlayerKind(player.kind)
	out.PlayerKind = &kind
	if player.playerURL != "" {
		out.PlayerUrl = &player.playerURL
	}
	if player.wsURL != "" {
		out.WsUrl = &player.wsURL
	}
	if player.rtspURL != "" {
		out.RtspUrl = &player.rtspURL
	}
	return out
}

func (h Handler) mapOpenAPISwitchStreamSessionResult(r *http.Request, in vmsops.SwitchLiveStreamOutput) openapi.SwitchStreamSessionResult {
	return openapi.SwitchStreamSessionResult{
		EffectiveStreamType: openapi.SwitchStreamSessionResultEffectiveStreamType(in.EffectiveStreamType),
		Message:             in.Message,
		RequestedStreamType: openapi.SwitchStreamSessionResultRequestedStreamType(in.RequestedStreamType),
		Session:             h.mapOpenAPILiveStreamSession(r, in.Session),
		Switched:            in.Switched,
	}
}

func toOptionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
