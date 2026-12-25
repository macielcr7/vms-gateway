package streams

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

type startStreamsRequestDTO struct {
	CameraIDs  []int64 `json:"camera_ids" valid:"required"`
	StreamType string  `json:"stream_type,omitempty" valid:"optional,in(main|sub)"`
}

type heartbeatStreamSessionRequestDTO struct {
	SessionID int64   `json:"session_id" valid:"required~must be greater than 0,positive"`
	StreamID  *string `json:"stream_id,omitempty"`
}

type heartbeatStreamSessionsBatchRequestDTO struct {
	Items []heartbeatStreamSessionRequestDTO `json:"items" valid:"required"`
}

type recoverStreamSessionRequestDTO struct {
	SessionID int64   `json:"session_id" valid:"required~must be greater than 0,positive"`
	StreamID  *string `json:"stream_id,omitempty"`
}

type switchStreamSessionRequestDTO struct {
	SessionID  int64  `json:"session_id" valid:"required~must be greater than 0,positive"`
	CameraID   int64  `json:"camera_id" valid:"required~must be greater than 0,positive"`
	StreamType string `json:"stream_type" valid:"required,in(main|sub)"`
	Reason     string `json:"reason,omitempty" valid:"optional,in(manual|recover|auto_grid|auto_stall|auto_low_fps|auto_queue_drops|auto_player_error|fallback_start_failed)"`
}

type stopStreamSessionRequestDTO struct {
	SessionID int64 `json:"session_id" valid:"required~must be greater than 0,positive"`
}

type stopStreamSessionsBatchRequestDTO struct {
	SessionIDs []int64 `json:"session_ids" valid:"required"`
}

func (h Handler) GetV1VmsStreams(c *gin.Context, params openapi.GetV1VmsStreamsParams) {
	c.Header("Cache-Control", "private, no-store")
	h.ctx.ServeAuthJSON(c, "gateway.streams.list", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, nil, nil, nil)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		filter := livestreamsessionrepo.ListFilter{OnlyActive: true}
		if params.DvrId != nil {
			if httpErr := shared.ValidateStruct(struct {
				DvrID int64 `json:"dvr_id" valid:"required~must be greater than 0,positive"`
			}{DvrID: *params.DvrId}); httpErr != nil {
				return 0, nil, httpErr
			}
			filter.DvrID = uint64(*params.DvrId)
		}
		if params.CameraId != nil {
			if httpErr := shared.ValidateStruct(struct {
				CameraID int64 `json:"camera_id" valid:"required~must be greater than 0,positive"`
			}{CameraID: *params.CameraId}); httpErr != nil {
				return 0, nil, httpErr
			}
			filter.CameraID = uint64(*params.CameraId)
		}
		if params.OnlyActive != nil {
			filter.OnlyActive = *params.OnlyActive
		}

		items, meta, err := h.ctx.Deps.VmsUC.ListLiveStreamSessions(r.Context(), middleware.RequestContext(r), p, filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		// Read the cache only after the authorized, condominium-scoped page
		// has been loaded. Never attach current counts to historical listings.
		var playback videoperformance.Playback
		if filter.OnlyActive && len(items) > 0 && h.ctx.Deps.VideoPlayback != nil {
			playback = h.ctx.Deps.VideoPlayback()
		}
		out := make([]openapi.LiveStreamSession, 0, len(items))
		for _, item := range items {
			session := h.mapOpenAPILiveStreamSession(r, item)
			if filter.OnlyActive {
				session.Playback = mapCameraPlayback(playback, item)
			}
			out = append(out, session)
		}

		return http.StatusOK, openapi.LiveStreamSessionListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) GetV1VmsStreamsSessionId(c *gin.Context, sessionId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.streams.get", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			SessionID int64 `json:"session_id" valid:"required~must be greater than 0,positive"`
		}{SessionID: sessionId}); httpErr != nil {
			return 0, nil, httpErr
		}

		session, err := h.ctx.Deps.VmsUC.GetLiveStreamSession(r.Context(), middleware.RequestContext(r), uint64(sessionId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.LiveStreamSessionResponse{
			Data: h.mapOpenAPILiveStreamSession(r, session),
		}, nil
	})
}

func (h Handler) GetV1VmsStreamsSessionIdPlayer(c *gin.Context, sessionId int64, params openapi.GetV1VmsStreamsSessionIdPlayerParams) {
	h.ctx.Mw.WrapPublicMedia("gateway.streams.player", func(r *http.Request) string {
		return middleware.PublicMediaSessionRateLimitKey("gateway.streams.player", uint64(sessionId), middleware.ClientIP(r))
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			SessionID int64 `json:"session_id" valid:"required~must be greater than 0,positive"`
			Expires   int64 `json:"expires" valid:"required~must be greater than 0,positive"`
		}{
			SessionID: sessionId,
			Expires:   params.Expires,
		}); httpErr != nil {
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		signature := strings.TrimSpace(params.Signature)
		if signature == "" {
			middleware.WriteError(w, http.StatusBadRequest, "bad_request", "validation failed", []any{
				map[string]any{"field": "signature", "message": "required"},
			})
			return
		}

		now := time.Now().UTC()
		if now.After(time.Unix(params.Expires, 0).UTC()) {
			middleware.WriteError(w, http.StatusForbidden, "forbidden", "player_url_expired", nil)
			return
		}
		if !h.verifyPlayerURLSignature(uint64(sessionId), params.Expires, signature) {
			middleware.WriteError(w, http.StatusForbidden, "forbidden", "invalid_player_url_signature", nil)
			return
		}

		session, err := h.ctx.Deps.VmsUC.GetLiveStreamSession(r.Context(), middleware.RequestContext(r), uint64(sessionId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}
		if !session.ExpiresAt.IsZero() && !session.ExpiresAt.UTC().After(now) {
			middleware.WriteError(w, http.StatusNotFound, "not_found", "live_stream_session_expired", nil)
			return
		}

		var mode string
		if params.Mode != nil {
			mode = string(*params.Mode)
		}
		redirectURL, err := h.playerRedirectURL(r, session, mode, params.Expires)
		if err != nil {
			middleware.WriteError(w, http.StatusInternalServerError, "internal_error", "player_url_unavailable", nil)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, redirectURL, http.StatusFound)
	})).ServeHTTP(c.Writer, c.Request)
}

func (h Handler) PostV1VmsDvrDvrIdStreamsStart(c *gin.Context, dvrId int64) {
	policy := vmsshared.ReplayDvrBatch(dvrId, h.ctx.Deps.VmsUC)
	start := middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.streams.start", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			DvrID int64 `json:"dvr_id" valid:"required~must be greater than 0,positive"`
		}{DvrID: dvrId}); httpErr != nil {
			return 0, nil, httpErr
		}

		var req startStreamsRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		if httpErr := shared.ValidateBatchItemCount("camera_ids", len(req.CameraIDs)); httpErr != nil {
			return 0, nil, httpErr
		}
		cameraIDs := make([]uint64, 0, len(req.CameraIDs))
		for i, id := range req.CameraIDs {
			if httpErr := shared.ValidateStruct(struct {
				CameraID int64 `json:"camera_id" valid:"required~must be greater than 0,positive"`
			}{CameraID: id}); httpErr != nil {
				return 0, nil, shared.PrefixValidationError(fmt.Sprintf("camera_ids[%d]", i), httpErr)
			}
			cameraIDs = append(cameraIDs, uint64(id))
		}

		results, err := h.ctx.Deps.VmsUC.StartStreamsWithPreference(r.Context(), middleware.RequestContext(r), uint64(dvrId), cameraIDs, cameraentity.StreamType(req.StreamType))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, vmsshared.ToOpenAPIBatchResponse(r, results), nil
	})
	h.ctx.ServeAuthJSON(c, "gateway.streams.start", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		status, body, httpErr := start(r)
		if httpErr != nil || status != http.StatusOK {
			return status, body, httpErr
		}
		result, httpErr := h.withLiveStartPlayerURLs(r, uint64(dvrId), body)
		return status, result, httpErr
	})
}

func (h Handler) PostV1VmsStreamsHeartbeat(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.streams.heartbeat", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req heartbeatStreamSessionRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		session, err := h.ctx.Deps.VmsUC.HeartbeatStreamSession(r.Context(), middleware.RequestContext(r), uint64(req.SessionID), req.StreamID)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.LiveStreamSessionResponse{
			Data: h.mapOpenAPILiveStreamSession(r, session),
		}, nil
	})
}

func (h Handler) PostV1VmsStreamsHeartbeatBatch(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.streams.heartbeat.batch", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req heartbeatStreamSessionsBatchRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		if httpErr := shared.ValidateBatchItemCount("items", len(req.Items)); httpErr != nil {
			return 0, nil, httpErr
		}
		items := make([]vmsops.BatchHeartbeatStreamSessionItem, 0, len(req.Items))
		for i, item := range req.Items {
			if httpErr := shared.ValidateStruct(&item); httpErr != nil {
				return 0, nil, shared.PrefixValidationError(fmt.Sprintf("items[%d]", i), httpErr)
			}
			items = append(items, vmsops.BatchHeartbeatStreamSessionItem{
				SessionID: uint64(item.SessionID),
				StreamID:  item.StreamID,
			})
		}

		results, err := h.ctx.Deps.VmsUC.BatchHeartbeatStreamSessions(r.Context(), middleware.RequestContext(r), items)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := openapi.BatchHeartbeatStreamSessionResponse{
			Results: map[string]openapi.BatchHeartbeatStreamSessionItemResult{},
		}
		if cid := middleware.CorrelationID(r); cid != "" {
			out.CorrelationId = &cid
		}
		if rid := middleware.RequestID(r); rid != "" {
			out.RequestId = &rid
		}

		for sessionID, item := range results {
			entry := openapi.BatchHeartbeatStreamSessionItemResult{
				Status: openapi.BatchHeartbeatStreamSessionItemResultStatus(item.Status),
			}
			if item.Message != "" {
				msg := item.Message
				entry.Message = &msg
			}
			if item.Status == "ok" {
				session := h.mapOpenAPILiveStreamSession(r, item.Session)
				entry.Session = &session
			}
			out.Results[strconv.FormatUint(sessionID, 10)] = entry
		}

		return http.StatusOK, out, nil
	})
}

func (h Handler) PostV1VmsStreamsRecover(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.streams.recover", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req recoverStreamSessionRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		out, err := h.ctx.Deps.VmsUC.RecoverStreamSession(r.Context(), middleware.RequestContext(r), uint64(req.SessionID), req.StreamID)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.RecoverStreamSessionResponse{
			Data: openapi.RecoverStreamSessionResult{
				Message:   out.Message,
				Recovered: out.Recovered,
				Session:   h.mapOpenAPILiveStreamSession(r, out.Session),
			},
		}, nil
	})
}

func (h Handler) PostV1VmsStreamsSwitch(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.streams.switch", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req switchStreamSessionRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		out, err := h.ctx.Deps.VmsUC.SwitchLiveStream(
			r.Context(),
			middleware.RequestContext(r),
			uint64(req.SessionID),
			uint64(req.CameraID),
			cameraentity.StreamType(req.StreamType),
			req.Reason,
		)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.SwitchStreamSessionResponse{
			Data: h.mapOpenAPISwitchStreamSessionResult(r, out),
		}, nil
	})
}

func (h Handler) PostV1VmsStreamsStop(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.streams.stop", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req stopStreamSessionRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		out, err := h.ctx.Deps.VmsUC.StopStreamSession(r.Context(), middleware.RequestContext(r), uint64(req.SessionID))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.StopStreamSessionResponse{
			Data: openapi.StopStreamSessionResult{
				ActiveSessions: int(out.ActiveSessions),
				CameraId:       int64(out.Session.CameraID),
				DvrId:          int64(out.Session.DvrID),
				Message:        toOptionalString(out.Message),
				ProducerAction: openapi.StopStreamSessionResultProducerAction(out.ProducerAction),
				SessionId:      int64(out.Session.ID),
			},
		}, nil
	})
}

func (h Handler) PostV1VmsStreamsStopBatch(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.streams.stop.batch", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req stopStreamSessionsBatchRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		if httpErr := shared.ValidateBatchItemCount("session_ids", len(req.SessionIDs)); httpErr != nil {
			return 0, nil, httpErr
		}
		sessionIDs := make([]uint64, 0, len(req.SessionIDs))
		for i, sessionID := range req.SessionIDs {
			if httpErr := shared.ValidateStruct(struct {
				SessionID int64 `json:"session_id" valid:"required~must be greater than 0,positive"`
			}{SessionID: sessionID}); httpErr != nil {
				return 0, nil, shared.PrefixValidationError(fmt.Sprintf("session_ids[%d]", i), httpErr)
			}
			sessionIDs = append(sessionIDs, uint64(sessionID))
		}

		results, err := h.ctx.Deps.VmsUC.BatchStopStreamSessions(r.Context(), middleware.RequestContext(r), sessionIDs)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := openapi.BatchStopStreamSessionResponse{
			Results: map[string]openapi.BatchStopStreamSessionItemResult{},
		}
		if cid := middleware.CorrelationID(r); cid != "" {
			out.CorrelationId = &cid
		}
		if rid := middleware.RequestID(r); rid != "" {
			out.RequestId = &rid
		}

		for sessionID, item := range results {
			entry := openapi.BatchStopStreamSessionItemResult{
				Status: openapi.BatchStopStreamSessionItemResultStatus(item.Status),
			}
			if item.Message != "" {
				msg := item.Message
				entry.Message = &msg
			}
			if item.Status == "ok" {
				data := openapi.StopStreamSessionResult{
					ActiveSessions: int(item.Output.ActiveSessions),
					CameraId:       int64(item.Output.Session.CameraID),
					DvrId:          int64(item.Output.Session.DvrID),
					Message:        toOptionalString(item.Output.Message),
					ProducerAction: openapi.StopStreamSessionResultProducerAction(item.Output.ProducerAction),
					SessionId:      int64(item.Output.Session.ID),
				}
				entry.Data = &data
			}
			out.Results[strconv.FormatUint(sessionID, 10)] = entry
		}

		return http.StatusOK, out, nil
	})
}
