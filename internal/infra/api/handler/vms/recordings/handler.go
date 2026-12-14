package recordings

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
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

type startRecordingsRequestDTO struct {
	Recordings []recordingStartItemDTO `json:"recordings" valid:"required"`
}

type recordingStartItemDTO struct {
	CameraID      int64  `json:"camera_id" valid:"required~must be greater than 0,positive"`
	Seconds       int64  `json:"seconds" valid:"required~must be between 1 and 4294967295,range(1|4294967295)"`
	RecordingType string `json:"recording_type,omitempty" valid:"optional,in(manual|motion|scheduled)"`
}

type recoverRecordingRequestDTO struct {
	RecordingID int64 `json:"recording_id" valid:"required~must be greater than 0,positive"`
}

func (r *recordingStartItemDTO) Normalize() {
	r.RecordingType = strings.TrimSpace(r.RecordingType)
}

func (h Handler) GetV1VmsRecordings(c *gin.Context, params openapi.GetV1VmsRecordingsParams) {
	h.ctx.ServeAuthJSON(c, "gateway.recordings.list", "recordings.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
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
		filter := recordingrepo.ListFilter{Query: p.Query, From: params.From, To: params.To}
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
			Status string `json:"status" valid:"optional,in(pending|processing|completed|failed)"`
		}{Status: filter.Status}); httpErr != nil {
			return 0, nil, httpErr
		}

		items, meta, err := h.ctx.Deps.VmsUC.ListRecordings(r.Context(), middleware.RequestContext(r), p, filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.Recording, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIRecording(item))
		}
		return http.StatusOK, openapi.RecordingListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1VmsDvrDvrIdRecordingsStart(c *gin.Context, dvrId int64) {
	policy := vmsshared.ReplayDvrBatch(dvrId, h.ctx.Deps.VmsUC)
	h.ctx.ServeAuthJSON(c, "gateway.recordings.start", "recordings.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.recordings.start", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				DvrID int64 `json:"dvr_id" valid:"required~must be greater than 0,positive"`
			}{DvrID: dvrId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req startRecordingsRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			if httpErr := shared.ValidateBatchItemCount("recordings", len(req.Recordings)); httpErr != nil {
				return 0, nil, httpErr
			}
			items := make([]vmsopsuc.StartRecordingsItem, 0, len(req.Recordings))
			for i := range req.Recordings {
				it := &req.Recordings[i]
				if httpErr := shared.ValidateStruct(it); httpErr != nil {
					return 0, nil, shared.PrefixValidationError(fmt.Sprintf("recordings[%d]", i), httpErr)
				}

				items = append(items, vmsopsuc.StartRecordingsItem{
					CameraID:      uint64(it.CameraID),
					Seconds:       uint32(it.Seconds),
					RecordingType: parseRecordingType(it.RecordingType),
				})
			}

			results, err := h.ctx.Deps.VmsUC.StartRecordings(
				r.Context(),
				middleware.RequestContext(r),
				uint64(dvrId),
				middleware.UserID(r),
				items,
				time.Now().UTC(),
			)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, vmsshared.ToOpenAPIBatchResponse(r, results), nil
		}),
	)
}

func (h Handler) GetV1VmsRecordingsRecordingId(c *gin.Context, recordingId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.recordings.get", "recordings.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			RecordingID int64 `json:"recording_id" valid:"required~must be greater than 0,positive"`
		}{RecordingID: recordingId}); httpErr != nil {
			return 0, nil, httpErr
		}

		item, err := h.ctx.Deps.VmsUC.GetRecording(r.Context(), middleware.RequestContext(r), uint64(recordingId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.RecordingResponse{Data: toOpenAPIRecording(item)}, nil
	})
}

func (h Handler) PostV1VmsRecordingsRecordingIdConvert(c *gin.Context, recordingId int64) {
	policy := shared.ReplayResource(recordingId, h.ctx.Deps.VmsUC.GetRecording)
	h.ctx.ServeAuthJSON(c, "gateway.recordings.convert", "recordings.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.recordings.convert", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				RecordingID int64 `json:"recording_id" valid:"required~must be greater than 0,positive"`
			}{RecordingID: recordingId}); httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.VmsUC.RequestRecordingConversion(r.Context(), middleware.RequestContext(r), uint64(recordingId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusAccepted, openapi.RecordingResponse{Data: toOpenAPIRecording(item)}, nil
		}),
	)
}

func (h Handler) GetV1VmsRecordingsRecordingIdPlayback(c *gin.Context, recordingId int64) {
	h.ctx.Mw.WrapAuth("gateway.recordings.playback", "recordings.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			RecordingID int64 `json:"recording_id" valid:"required~must be greater than 0,positive"`
		}{RecordingID: recordingId}); httpErr != nil {
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		item, err := h.ctx.Deps.VmsUC.GetRecording(r.Context(), middleware.RequestContext(r), uint64(recordingId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		playbackPath := vmsshared.ResolvePlayableMediaPath(item.Mp4FilePath, item.FilePath)
		if playbackPath == "" {
			middleware.WriteError(w, http.StatusConflict, "conflict", "recording_not_playable", nil)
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

func (h Handler) GetV1VmsRecordingsRecordingIdSnapshot(c *gin.Context, recordingId int64, params openapi.GetV1VmsRecordingsRecordingIdSnapshotParams) {
	h.ctx.Mw.WrapAuth("gateway.recordings.snapshot", "recordings.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			RecordingID int64 `json:"recording_id" valid:"required~must be greater than 0,positive"`
		}{RecordingID: recordingId}); httpErr != nil {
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

		item, err := h.ctx.Deps.VmsUC.GetRecording(r.Context(), middleware.RequestContext(r), uint64(recordingId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		playbackPath := vmsshared.ResolvePlayableMediaPath(item.Mp4FilePath, item.FilePath)
		if playbackPath == "" {
			middleware.WriteError(w, http.StatusConflict, "conflict", "recording_not_playable", nil)
			return
		}

		h.ctx.ServeGeneratedEvidence(w, r, playbackPath, evidenceartifactrepo.CreateParams{
			Kind:              "snapshot",
			AssetKind:         "recording",
			AssetID:           uint64(recordingId),
			DvrID:             item.DvrID,
			CameraID:          item.CameraID,
			SnapshotAtSeconds: snapshotAtSeconds,
		}, func(job *vmsshared.MediaGeneration) (vmsshared.GeneratedMediaFile, error) {
			return job.Snapshot(snapshotAtSeconds, fmt.Sprintf("recording-%d", recordingId))
		})
	})).ServeHTTP(c.Writer, c.Request)
}

func (h Handler) GetV1VmsRecordingsRecordingIdClip(c *gin.Context, recordingId int64, params openapi.GetV1VmsRecordingsRecordingIdClipParams) {
	h.ctx.Mw.WrapAuth("gateway.recordings.clip", "recordings.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			RecordingID int64 `json:"recording_id" valid:"required~must be greater than 0,positive"`
		}{RecordingID: recordingId}); httpErr != nil {
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		clipStartSeconds := float64(params.StartSeconds)
		clipEndSeconds := float64(params.EndSeconds)
		if math.IsNaN(clipStartSeconds) || math.IsInf(clipStartSeconds, 0) || math.IsNaN(clipEndSeconds) || math.IsInf(clipEndSeconds, 0) {
			middleware.WriteError(w, http.StatusBadRequest, "bad_request", "clip range must be a finite number", nil)
			return
		}

		item, err := h.ctx.Deps.VmsUC.GetRecording(r.Context(), middleware.RequestContext(r), uint64(recordingId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		playbackPath := vmsshared.ResolvePlayableMediaPath(item.Mp4FilePath, item.FilePath)
		if playbackPath == "" {
			middleware.WriteError(w, http.StatusConflict, "conflict", "recording_not_playable", nil)
			return
		}

		h.ctx.ServeGeneratedEvidence(w, r, playbackPath, evidenceartifactrepo.CreateParams{
			Kind:             "clip",
			AssetKind:        "recording",
			AssetID:          uint64(recordingId),
			DvrID:            item.DvrID,
			CameraID:         item.CameraID,
			ClipStartSeconds: clipStartSeconds,
			ClipEndSeconds:   clipEndSeconds,
		}, func(job *vmsshared.MediaGeneration) (vmsshared.GeneratedMediaFile, error) {
			return job.Clip(clipStartSeconds, clipEndSeconds, fmt.Sprintf("recording-%d", recordingId))
		})
	})).ServeHTTP(c.Writer, c.Request)
}

func (h Handler) GetV1VmsRecordingsRecordingIdExport(c *gin.Context, recordingId int64, params openapi.GetV1VmsRecordingsRecordingIdExportParams) {
	h.ctx.Mw.WrapAuth("gateway.recordings.export", "recordings.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpErr := shared.ValidateStruct(struct {
			RecordingID int64 `json:"recording_id" valid:"required~must be greater than 0,positive"`
		}{RecordingID: recordingId}); httpErr != nil {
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
		item, err := h.ctx.Deps.VmsUC.GetRecording(r.Context(), rctx, uint64(recordingId))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		playbackPath := vmsshared.ResolvePlayableMediaPath(item.Mp4FilePath, item.FilePath)
		if playbackPath == "" {
			middleware.WriteError(w, http.StatusConflict, "conflict", "recording_not_playable", nil)
			return
		}

		manifest := vmsshared.MediaEvidenceExportManifest{
			Version:           "v1",
			GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
			ExportedByUserID:  rctx.UserID,
			AssetKind:         "recording",
			AssetID:           uint64(recordingId),
			DvrID:             item.DvrID,
			CameraID:          item.CameraID,
			Status:            item.Status,
			FilePath:          item.FilePath,
			PlaybackPath:      playbackPath,
			SnapshotAtSeconds: &snapshotAtSeconds,
			ClipStartSeconds:  &clipStartSeconds,
			ClipEndSeconds:    &clipEndSeconds,
		}
		name := fmt.Sprintf("recording-%d", recordingId)
		h.ctx.ServeGeneratedEvidence(w, r, playbackPath, evidenceartifactrepo.CreateParams{
			Kind:              "export",
			AssetKind:         "recording",
			AssetID:           uint64(recordingId),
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

func (h Handler) PostV1VmsRecordingsRecover(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.recordings.recover", "recordings.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req recoverRecordingRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		out, err := h.ctx.Deps.VmsUC.RecoverRecording(r.Context(), middleware.RequestContext(r), uint64(req.RecordingID))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		payload := openapi.RecoverRecordingResponse{
			Data: openapi.RecoverRecordingResult{
				Message:         out.Message,
				Recovered:       out.Recovered,
				SourceRecording: toOpenAPIRecording(out.SourceRecording),
			},
		}
		if out.Recording.ID != 0 {
			item := toOpenAPIRecording(out.Recording)
			payload.Data.Recording = &item
		}

		return http.StatusOK, payload, nil
	})
}

func toOpenAPIRecording(item recording.Recording) openapi.Recording {
	output := openapi.Recording{
		Mp4DurationSeconds: item.Mp4DurationSeconds,
		Id:                 int64(item.ID),
		DvrId:              int64(item.DvrID),
		CameraId:           int64(item.CameraID),
		UserId:             int64(item.UserID),
		DurationSeconds:    int(item.DurationSeconds),
		StartTime:          item.StartTime,
		EndTime:            item.EndTime,
		RecordingType:      normalizeRecordingTypeForAPI(item.RecordingType),
		Status:             normalizeRecordingStatusForAPI(item.Status),
		ConversionStatus:   normalizeRecordingConversionStatusForAPI(item.ConversionStatus),
	}
	if item.CapturedDurationMS != nil && *item.CapturedDurationMS > 0 {
		value := int64(*item.CapturedDurationMS)
		output.CapturedDurationMs = &value
	}
	if effective := effectiveRecordingFilePath(item); effective != "" {
		output.FilePath = &effective
	}
	if strings.TrimSpace(item.Mp4FilePath) != "" {
		output.Mp4FilePath = &item.Mp4FilePath
	}
	if item.StatusMessage == "" {
		output.StatusMessage = nil
	} else {
		output.StatusMessage = &item.StatusMessage
	}
	if item.ReplacementRecordingID != 0 {
		value := int64(item.ReplacementRecordingID)
		output.ReplacementRecordingId = &value
	}
	if item.RootRecordingID != 0 {
		value := int64(item.RootRecordingID)
		output.RootRecordingId = &value
	}
	return output
}

func effectiveRecordingFilePath(item recording.Recording) string {
	if strings.TrimSpace(item.Mp4FilePath) != "" {
		return item.Mp4FilePath
	}
	return item.FilePath
}

func normalizeRecordingTypeForAPI(value recording.RecordingType) openapi.RecordingRecordingType {
	switch value {
	case recording.RecordingTypeManual:
		return openapi.RecordingRecordingTypeManual
	case recording.RecordingTypeMotion:
		return openapi.RecordingRecordingTypeMotion
	case recording.RecordingTypeScheduled:
		return openapi.RecordingRecordingTypeScheduled
	default:
		return openapi.RecordingRecordingTypeUnspecified
	}
}

func normalizeRecordingStatusForAPI(value string) openapi.RecordingStatus {
	switch value {
	case "processing":
		return openapi.RecordingStatusProcessing
	case "completed":
		return openapi.RecordingStatusCompleted
	case "failed":
		return openapi.RecordingStatusFailed
	default:
		return openapi.RecordingStatusPending
	}
}

func normalizeRecordingConversionStatusForAPI(value string) openapi.RecordingConversionStatus {
	switch value {
	case "queued":
		return openapi.RecordingConversionStatusQueued
	case "converting":
		return openapi.RecordingConversionStatusConverting
	case "completed":
		return openapi.RecordingConversionStatusCompleted
	case "failed":
		return openapi.RecordingConversionStatusFailed
	case "skipped":
		return openapi.RecordingConversionStatusSkipped
	default:
		return openapi.RecordingConversionStatusPending
	}
}

func parseRecordingType(v string) recording.RecordingType {
	switch strings.TrimSpace(v) {
	case "", string(recording.RecordingTypeManual):
		return recording.RecordingTypeManual
	case string(recording.RecordingTypeMotion):
		return recording.RecordingTypeMotion
	case string(recording.RecordingTypeScheduled):
		return recording.RecordingTypeScheduled
	default:
		return recording.RecordingTypeUnspecified
	}
}
