package replays

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	replaysession "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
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

type recoverReplaySessionRequestDTO struct {
	ReplaySessionID int64 `json:"replay_session_id" valid:"required~must be greater than 0,positive"`
}

func (h Handler) GetV1VmsReplays(c *gin.Context, params openapi.GetV1VmsReplaysParams) {
	h.ctx.ServeAuthJSON(c, "gateway.replays.list", "replays.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var sort *string
		if params.Sort != nil {
			s := strings.TrimSpace(string(*params.Sort))
			sort = &s
		}
		var order *string
		if params.Order != nil {
			o := strings.TrimSpace(string(*params.Order))
			order = &o
		}
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, sort, order, params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		if httpErr := vmsshared.ValidateMediaWindowQuery(r.URL.Query()); httpErr != nil {
			return 0, nil, httpErr
		}
		filter := replaysessionrepo.ListFilter{Query: p.Query, From: params.From, To: params.To}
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
		if params.Status != nil {
			filter.Status = strings.TrimSpace(string(*params.Status))
		}
		if httpErr := shared.ValidateStruct(struct {
			Status string `json:"status" valid:"optional,in(pending|downloading|completed|failed)"`
		}{Status: filter.Status}); httpErr != nil {
			return 0, nil, httpErr
		}

		items, meta, err := h.ctx.Deps.VmsUC.ListReplaySessions(r.Context(), middleware.RequestContext(r), p, filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.ReplaySession, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIReplaySession(item))
		}
		return http.StatusOK, openapi.ReplaySessionListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) GetV1VmsReplaysReplaySessionId(c *gin.Context, replaySessionId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.replays.get", "replays.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ReplaySessionID int64 `json:"replay_session_id" valid:"required~must be greater than 0,positive"`
		}{ReplaySessionID: replaySessionId}); httpErr != nil {
			return 0, nil, httpErr
		}

		item, err := h.ctx.Deps.VmsUC.GetReplaySession(r.Context(), middleware.RequestContext(r), uint64(replaySessionId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.ReplaySessionResponse{Data: toOpenAPIReplaySession(item)}, nil
	})
}

func (h Handler) PostV1VmsReplaysReplaySessionIdConvert(c *gin.Context, replaySessionId int64) {
	policy := shared.ReplayResource(replaySessionId, h.ctx.Deps.VmsUC.GetReplaySession)
	h.ctx.ServeAuthJSON(c, "gateway.replays.convert", "replays.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.replays.convert", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ReplaySessionID int64 `json:"replay_session_id" valid:"required~must be greater than 0,positive"`
			}{ReplaySessionID: replaySessionId}); httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.VmsUC.RequestReplayConversion(r.Context(), middleware.RequestContext(r), uint64(replaySessionId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusAccepted, openapi.ReplaySessionResponse{Data: toOpenAPIReplaySession(item)}, nil
		}),
	)
}

func (h Handler) GetV1VmsReplaysReplaySessionIdPlayback(c *gin.Context, replaySessionId int64) {
	h.ctx.Mw.WrapAuth("gateway.replays.playback", "replays.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			ReplaySessionID int64 `json:"replay_session_id" valid:"required~must be greater than 0,positive"`
		}{ReplaySessionID: replaySessionId}); httpErr != nil {
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		item, err := h.ctx.Deps.VmsUC.GetReplaySession(r.Context(), middleware.RequestContext(r), uint64(replaySessionId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		playbackPath := vmsshared.ResolvePlayableMediaPath(item.Mp4FilePath, item.FilePath)
		if playbackPath == "" {
			middleware.WriteError(w, http.StatusConflict, "conflict", "replay_not_playable", nil)
			return
		}

		h.ctx.Deps.MediaTransfers.Serve(middleware.MediaPlayback, w, r, func(w http.ResponseWriter, r *http.Request) {
			if err := vmsshared.ServeMP4(w, r, vmsshared.MediaPlaybackConfig{
				StorageDriver: h.ctx.Cfg.PlaybackStorageDriver(),
				BasePath:      h.ctx.Cfg.MediaBasePath,
			}, h.ctx.Deps.MediaPlaybackStore, playbackPath); err != nil {
				if err == http.ErrAbortHandler {
					panic(err)
				}
				switch err.Error() {
				case "playback_not_supported_for_storage_driver":
					middleware.WriteError(w, http.StatusConflict, "conflict", "playback_not_supported_for_storage_driver", nil)
				case "playback_file_missing", "playback_base_path_missing", "playback_file_invalid":
					middleware.WriteError(w, http.StatusConflict, "conflict", err.Error(), nil)
				case "playback_file_not_found":
					middleware.WriteError(w, http.StatusNotFound, "not_found", err.Error(), nil)
				default:
					middleware.WriteError(w, http.StatusInternalServerError, "internal_error", "internal error", nil)
				}
				return
			}
		})
	})).ServeHTTP(c.Writer, c.Request)
}

func (h Handler) GetV1VmsReplaysReplaySessionIdSnapshot(c *gin.Context, replaySessionId int64, params openapi.GetV1VmsReplaysReplaySessionIdSnapshotParams) {
	h.ctx.Mw.WrapAuth("gateway.replays.snapshot", "replays.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			ReplaySessionID int64 `json:"replay_session_id" valid:"required~must be greater than 0,positive"`
		}{ReplaySessionID: replaySessionId}); httpErr != nil {
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		snapshotAtSeconds := 0.0
		if params.AtSeconds != nil {
			snapshotAtSeconds = float64(*params.AtSeconds)
		}
		if math.IsNaN(snapshotAtSeconds) || math.IsInf(snapshotAtSeconds, 0) || snapshotAtSeconds < 0 {
			middleware.WriteError(w, http.StatusBadRequest, "bad_request", "at_seconds must be greater than or equal to 0", nil)
			return
		}

		item, err := h.ctx.Deps.VmsUC.GetReplaySession(r.Context(), middleware.RequestContext(r), uint64(replaySessionId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		playbackPath := vmsshared.ResolvePlayableMediaPath(item.Mp4FilePath, item.FilePath)
		if playbackPath == "" {
			middleware.WriteError(w, http.StatusConflict, "conflict", "replay_not_playable", nil)
			return
		}

		h.ctx.ServeGeneratedEvidence(w, r, playbackPath, evidenceartifactrepo.CreateParams{
			Kind:              "snapshot",
			AssetKind:         "replay",
			AssetID:           uint64(replaySessionId),
			DvrID:             item.DvrID,
			CameraID:          item.CameraID,
			SnapshotAtSeconds: snapshotAtSeconds,
		}, func(job *vmsshared.MediaGeneration) (vmsshared.GeneratedMediaFile, error) {
			return job.Snapshot(snapshotAtSeconds, fmt.Sprintf("replay-%d", replaySessionId))
		})
	})).ServeHTTP(c.Writer, c.Request)
}

func (h Handler) GetV1VmsReplaysReplaySessionIdClip(c *gin.Context, replaySessionId int64, params openapi.GetV1VmsReplaysReplaySessionIdClipParams) {
	h.ctx.Mw.WrapAuth("gateway.replays.clip", "replays.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			ReplaySessionID int64 `json:"replay_session_id" valid:"required~must be greater than 0,positive"`
		}{ReplaySessionID: replaySessionId}); httpErr != nil {
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		clipStartSeconds := float64(params.StartSeconds)
		clipEndSeconds := float64(params.EndSeconds)
		if math.IsNaN(clipStartSeconds) || math.IsInf(clipStartSeconds, 0) || math.IsNaN(clipEndSeconds) || math.IsInf(clipEndSeconds, 0) {
			middleware.WriteError(w, http.StatusBadRequest, "bad_request", "clip range must be a finite number", nil)
			return
		}

		item, err := h.ctx.Deps.VmsUC.GetReplaySession(r.Context(), middleware.RequestContext(r), uint64(replaySessionId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		playbackPath := vmsshared.ResolvePlayableMediaPath(item.Mp4FilePath, item.FilePath)
		if playbackPath == "" {
			middleware.WriteError(w, http.StatusConflict, "conflict", "replay_not_playable", nil)
			return
		}

		h.ctx.ServeGeneratedEvidence(w, r, playbackPath, evidenceartifactrepo.CreateParams{
			Kind:             "clip",
			AssetKind:        "replay",
			AssetID:          uint64(replaySessionId),
			DvrID:            item.DvrID,
			CameraID:         item.CameraID,
			ClipStartSeconds: clipStartSeconds,
			ClipEndSeconds:   clipEndSeconds,
		}, func(job *vmsshared.MediaGeneration) (vmsshared.GeneratedMediaFile, error) {
			return job.Clip(clipStartSeconds, clipEndSeconds, fmt.Sprintf("replay-%d", replaySessionId))
		})
	})).ServeHTTP(c.Writer, c.Request)
}

func (h Handler) GetV1VmsReplaysReplaySessionIdExport(c *gin.Context, replaySessionId int64, params openapi.GetV1VmsReplaysReplaySessionIdExportParams) {
	h.ctx.Mw.WrapAuth("gateway.replays.export", "replays.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			ReplaySessionID int64 `json:"replay_session_id" valid:"required~must be greater than 0,positive"`
		}{ReplaySessionID: replaySessionId}); httpErr != nil {
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		snapshotAtSeconds := float64(params.SnapshotAtSeconds)
		clipStartSeconds := float64(params.ClipStartSeconds)
		clipEndSeconds := float64(params.ClipEndSeconds)
		if math.IsNaN(snapshotAtSeconds) || math.IsInf(snapshotAtSeconds, 0) || snapshotAtSeconds < 0 {
			middleware.WriteError(w, http.StatusBadRequest, "bad_request", "snapshot_at_seconds must be greater than or equal to 0", nil)
			return
		}
		if math.IsNaN(clipStartSeconds) || math.IsInf(clipStartSeconds, 0) || math.IsNaN(clipEndSeconds) || math.IsInf(clipEndSeconds, 0) {
			middleware.WriteError(w, http.StatusBadRequest, "bad_request", "clip range must be a finite number", nil)
			return
		}

		rctx := middleware.RequestContext(r)
		item, err := h.ctx.Deps.VmsUC.GetReplaySession(r.Context(), rctx, uint64(replaySessionId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		playbackPath := vmsshared.ResolvePlayableMediaPath(item.Mp4FilePath, item.FilePath)
		if playbackPath == "" {
			middleware.WriteError(w, http.StatusConflict, "conflict", "replay_not_playable", nil)
			return
		}

		manifest := vmsshared.MediaEvidenceExportManifest{
			Version:           "v1",
			GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
			ExportedByUserID:  rctx.UserID,
			AssetKind:         "replay",
			AssetID:           uint64(replaySessionId),
			DvrID:             item.DvrID,
			CameraID:          item.CameraID,
			Status:            item.Status,
			FilePath:          item.FilePath,
			PlaybackPath:      playbackPath,
			SnapshotAtSeconds: &snapshotAtSeconds,
			ClipStartSeconds:  &clipStartSeconds,
			ClipEndSeconds:    &clipEndSeconds,
		}
		name := fmt.Sprintf("replay-%d", replaySessionId)
		h.ctx.ServeGeneratedEvidence(w, r, playbackPath, evidenceartifactrepo.CreateParams{
			Kind:              "export",
			AssetKind:         "replay",
			AssetID:           uint64(replaySessionId),
			DvrID:             item.DvrID,
			CameraID:          item.CameraID,
			SnapshotAtSeconds: snapshotAtSeconds,
			ClipStartSeconds:  clipStartSeconds,
			ClipEndSeconds:    clipEndSeconds,
		}, func(job *vmsshared.MediaGeneration) (vmsshared.GeneratedMediaFile, error) {
			return job.Export(name+"-evidence", name, manifest)
		})
	})).ServeHTTP(c.Writer, c.Request)
}

func (h Handler) PostV1VmsReplaysRecover(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.replays.recover", "replays.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req recoverReplaySessionRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		out, err := h.ctx.Deps.VmsUC.RecoverReplaySession(r.Context(), middleware.RequestContext(r), uint64(req.ReplaySessionID))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		payload := openapi.RecoverReplaySessionResponse{
			Data: openapi.RecoverReplaySessionResult{
				Message:             out.Message,
				Recovered:           out.Recovered,
				SourceReplaySession: toOpenAPIReplaySession(out.SourceSession),
			},
		}
		if out.ReplaySession.ID != 0 {
			item := toOpenAPIReplaySession(out.ReplaySession)
			payload.Data.ReplaySession = &item
		}
		return http.StatusOK, payload, nil
	})
}

func toOpenAPIReplaySession(item replaysession.ReplaySession) openapi.ReplaySession {
	output := openapi.ReplaySession{
		Mp4DurationSeconds: item.Mp4DurationSeconds,
		Id:                 int64(item.ID),
		DvrId:              int64(item.DvrID),
		CameraId:           int64(item.CameraID),
		UserId:             int64(item.UserID),
		StartTime:          item.StartTime,
		EndTime:            item.EndTime,
		Status:             normalizeReplayStatusForAPI(item.Status),
		ConversionStatus:   normalizeReplayConversionStatusForAPI(item.ConversionStatus),
	}
	if effective := effectiveReplayFilePath(item); effective != "" {
		output.FilePath = &effective
	}
	if item.Mp4FilePath != "" {
		output.Mp4FilePath = &item.Mp4FilePath
	}
	return output
}

func effectiveReplayFilePath(item replaysession.ReplaySession) string {
	if strings.TrimSpace(item.Mp4FilePath) != "" {
		return item.Mp4FilePath
	}
	return item.FilePath
}

func normalizeReplayStatusForAPI(value string) openapi.ReplaySessionStatus {
	switch value {
	case "downloading":
		return openapi.ReplaySessionStatusDownloading
	case "completed":
		return openapi.ReplaySessionStatusCompleted
	case "failed":
		return openapi.ReplaySessionStatusFailed
	default:
		return openapi.ReplaySessionStatusPending
	}
}

func normalizeReplayConversionStatusForAPI(value string) openapi.ReplaySessionConversionStatus {
	switch value {
	case "queued":
		return openapi.ReplaySessionConversionStatusQueued
	case "converting":
		return openapi.ReplaySessionConversionStatusConverting
	case "completed":
		return openapi.ReplaySessionConversionStatusCompleted
	case "failed":
		return openapi.ReplaySessionConversionStatusFailed
	case "skipped":
		return openapi.ReplaySessionConversionStatusSkipped
	default:
		return openapi.ReplaySessionConversionStatusPending
	}
}
