package enginecallback

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	systemuc "github.com/macielcr7/vms-gateway/internal/application/usecase/system"
	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

type completeRecordingRequestDTO struct {
	CapturedDurationMS     *uint64 `json:"captured_duration_ms,omitempty" valid:"optional"`
	RecordingID            int64   `json:"recording_id" valid:"required~must be greater than 0,positive"`
	ContinuationGeneration uint64  `json:"continuation_generation,omitempty"`
	StartToken             string  `json:"start_token,omitempty"`
	Status                 string  `json:"status" valid:"required,in(completed|failed)"`
	Message                *string `json:"message,omitempty" valid:"optional,stringlength(0|500)"`
	SourceFrameRate        string  `json:"source_frame_rate,omitempty" valid:"optional,stringlength(0|64)"`
}

func (r *completeRecordingRequestDTO) Normalize() {
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
	r.SourceFrameRate = strings.TrimSpace(r.SourceFrameRate)
	if r.Message != nil {
		value := strings.TrimSpace(*r.Message)
		r.Message = &value
	}
}

type completeReplayRequestDTO struct {
	ReplaySessionID   int64  `json:"replay_session_id" valid:"required~must be greater than 0,positive"`
	CaptureGeneration uint64 `json:"capture_generation,omitempty"`
	Status            string `json:"status" valid:"required,in(completed|failed)"`
	SourceFrameRate   string `json:"source_frame_rate,omitempty" valid:"optional,stringlength(0|64)"`
}

func (r *completeReplayRequestDTO) Normalize() {
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
	r.SourceFrameRate = strings.TrimSpace(r.SourceFrameRate)
}

type upsertAlertRequestDTO struct {
	AlertType    string  `json:"alert_type" valid:"required,stringlength(1|50)"`
	Severity     string  `json:"severity" valid:"required,in(low|medium|high|critical)"`
	Title        string  `json:"title" valid:"required,stringlength(1|200)"`
	Message      string  `json:"message" valid:"required"`
	Source       string  `json:"source" valid:"required,stringlength(1|100)"`
	ResourceType *string `json:"resource_type,omitempty"`
	ResourceID   *uint64 `json:"resource_id,omitempty"`
}

func (r *upsertAlertRequestDTO) Normalize() {
	r.AlertType = strings.TrimSpace(r.AlertType)
	r.Severity = strings.ToLower(strings.TrimSpace(r.Severity))
	r.Title = strings.TrimSpace(r.Title)
	r.Message = strings.TrimSpace(r.Message)
	r.Source = strings.TrimSpace(r.Source)
	if r.ResourceType != nil {
		value := strings.TrimSpace(*r.ResourceType)
		r.ResourceType = &value
	}
}

func (h Handler) PostInternalV1EngineRecordingsComplete(c *gin.Context) {
	h.ctx.ServeInternalJSON(c, "gateway.internal.engine.recordings.complete", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req completeRecordingRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		req.Normalize()
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		input := vmsopsuc.CompleteRecordingInput{
			RecordingID:            uint64(req.RecordingID),
			Status:                 req.Status,
			Message:                optionalStringValue(req.Message),
			SourceFrameRate:        req.SourceFrameRate,
			CapturedDurationMS:     req.CapturedDurationMS,
			ContinuationGeneration: req.ContinuationGeneration,
			StartToken:             req.StartToken,
		}
		if c.FullPath() == "/internal/v1/engine/recordings/continuations/complete" {
			accepted, err := h.ctx.Deps.VmsUC.CompleteRecordingContinuation(r.Context(), serviceRequestContext(r), input)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			if !accepted {
				return http.StatusOK, gin.H{"accepted": false}, nil
			}
		} else if err := h.ctx.Deps.VmsUC.CompleteRecording(r.Context(), serviceRequestContext(r), input); err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusNoContent, nil, nil
	})
}

type desiredLiveCameraDTO struct {
	CameraID                uint64 `json:"cameraId"`
	Channel                 uint32 `json:"channel"`
	StreamType              uint32 `json:"streamType"`
	ContinuousStreamEnabled bool   `json:"continuousStreamEnabled"`
	ActiveLiveSessionCount  uint32 `json:"activeLiveSessionCount"`
}

type desiredLiveDvrRuntimeDTO struct {
	ConfigRevision string `json:"configRevision,omitempty"`
	DvrID          uint64 `json:"dvrId"`
	IPAddress      string `json:"ipAddress"`
	Port           uint32 `json:"port"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	Manufacturer   string `json:"manufacturer"`
	Model          string `json:"model"`
}

type desiredLiveDvrDTO struct {
	Dvr     desiredLiveDvrRuntimeDTO `json:"dvr"`
	Cameras []desiredLiveCameraDTO   `json:"cameras"`
}

type desiredLiveDvrsResponseDTO struct {
	Dvrs []desiredLiveDvrDTO `json:"dvrs"`
}

type desiredPreloadDvrsResponseDTO struct {
	Dvrs []desiredLiveDvrRuntimeDTO `json:"dvrs"`
}

type engineDrainConfigResponseDTO struct {
	DrainingEngineIDs []string `json:"drainingEngineIds"`
	DrainingPodNames  []string `json:"drainingPodNames"`
}

type engineMediaConversionConfigResponseDTO struct {
	AutoConversionEnabled bool `json:"autoConversionEnabled"`
}

func (h Handler) GetInternalV1EngineLiveProducersDesired(c *gin.Context) {
	h.ctx.ServeInternalJSON(c, "gateway.internal.engine.live_producers.desired", func(r *http.Request) (int, any, *middleware.HTTPError) {
		items, err := h.ctx.Deps.VmsUC.ListDesiredLiveDvrs(r.Context(), serviceRequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		response := desiredLiveDvrsResponseDTO{
			Dvrs: make([]desiredLiveDvrDTO, 0, len(items)),
		}
		for _, item := range items {
			cameraDTOs := make([]desiredLiveCameraDTO, 0, len(item.Cameras))
			for _, cam := range item.Cameras {
				cameraDTOs = append(cameraDTOs, desiredLiveCameraDTO{
					CameraID:                cam.CameraID,
					Channel:                 cam.Channel,
					StreamType:              cam.StreamType,
					ContinuousStreamEnabled: cam.ContinuousStreamEnabled,
					ActiveLiveSessionCount:  cam.ActiveLiveSessionCount,
				})
			}
			sort.Slice(cameraDTOs, func(i, j int) bool {
				if cameraDTOs[i].ActiveLiveSessionCount != cameraDTOs[j].ActiveLiveSessionCount {
					return cameraDTOs[i].ActiveLiveSessionCount > cameraDTOs[j].ActiveLiveSessionCount
				}
				return cameraDTOs[i].CameraID < cameraDTOs[j].CameraID
			})

			response.Dvrs = append(response.Dvrs, desiredLiveDvrDTO{
				Dvr:     toDesiredLiveDvrRuntimeDTO(item.Dvr),
				Cameras: cameraDTOs,
			})
		}

		sort.Slice(response.Dvrs, func(i, j int) bool {
			return response.Dvrs[i].Dvr.DvrID < response.Dvrs[j].Dvr.DvrID
		})

		return http.StatusOK, response, nil
	})
}

func (h Handler) GetInternalV1EnginePreloadDvrsDesired(c *gin.Context) {
	h.ctx.ServeInternalJSON(c, "gateway.internal.engine.preload_dvrs.desired", func(r *http.Request) (int, any, *middleware.HTTPError) {
		items, err := h.ctx.Deps.VmsUC.ListDesiredPreloadDvrs(r.Context(), serviceRequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		response := desiredPreloadDvrsResponseDTO{
			Dvrs: make([]desiredLiveDvrRuntimeDTO, 0, len(items)),
		}
		for _, item := range items {
			response.Dvrs = append(response.Dvrs, toDesiredLiveDvrRuntimeDTO(item))
		}

		sort.Slice(response.Dvrs, func(i, j int) bool {
			return response.Dvrs[i].DvrID < response.Dvrs[j].DvrID
		})

		return http.StatusOK, response, nil
	})
}

func toDesiredLiveDvrRuntimeDTO(item dvrentity.Dvr) desiredLiveDvrRuntimeDTO {
	revision := ""
	if !item.UpdatedAt.IsZero() {
		revision = item.UpdatedAt.UTC().Format(time.RFC3339Nano)
	}
	return desiredLiveDvrRuntimeDTO{
		ConfigRevision: revision,
		DvrID:          item.ID,
		IPAddress:      item.IPAddress,
		Port:           item.Port,
		Username:       item.Username,
		Password:       item.Password,
		Manufacturer:   dvrentity.NormalizeManufacturer(item.Manufacturer),
		Model:          item.Model,
	}
}

func (h Handler) GetInternalV1EngineDrainConfig(c *gin.Context) {
	h.ctx.ServeInternalJSON(c, "gateway.internal.engine.drain_config.get", func(r *http.Request) (int, any, *middleware.HTTPError) {
		cfg, err := h.ctx.Deps.SystemUC.GetEngineRoutingDrainConfig(r.Context(), serviceRequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, engineDrainConfigResponseDTO{
			DrainingEngineIDs: cfg.DrainingEngineIDs,
			DrainingPodNames:  cfg.DrainingPodNames,
		}, nil
	})
}

func (h Handler) GetInternalV1EngineMediaConversionConfig(c *gin.Context) {
	h.ctx.ServeInternalJSON(c, "gateway.internal.engine.media_conversion_config.get", func(r *http.Request) (int, any, *middleware.HTTPError) {
		cfg, err := h.ctx.Deps.SystemUC.GetMediaConversionConfig(r.Context(), serviceRequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, engineMediaConversionConfigResponseDTO{
			AutoConversionEnabled: cfg.AutoConversionEnabled,
		}, nil
	})
}

func (h Handler) PostInternalV1EngineReplaysComplete(c *gin.Context) {
	h.ctx.ServeInternalJSON(c, "gateway.internal.engine.replays.complete", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req completeReplayRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		accepted, err := h.ctx.Deps.VmsUC.CompleteReplay(r.Context(), serviceRequestContext(r), vmsopsuc.CompleteReplayInput{
			ReplaySessionID:   uint64(req.ReplaySessionID),
			CaptureGeneration: req.CaptureGeneration,
			Status:            req.Status,
			SourceFrameRate:   req.SourceFrameRate,
		})
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		if !accepted {
			return http.StatusOK, gin.H{"accepted": false}, nil
		}

		return http.StatusNoContent, nil, nil
	})
}

func (h Handler) PostInternalV1EngineAlertsUpsert(c *gin.Context) {
	h.ctx.ServeInternalJSON(c, "gateway.internal.engine.alerts.upsert", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req upsertAlertRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		req.Normalize()
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		item, _, err := h.ctx.Deps.SystemUC.UpsertAlert(r.Context(), serviceRequestContext(r), systemuc.UpsertAlertInput{
			AlertType:    req.AlertType,
			Severity:     alertentity.Severity(req.Severity),
			Title:        req.Title,
			Message:      req.Message,
			Source:       req.Source,
			ResourceType: req.ResourceType,
			ResourceID:   req.ResourceID,
		})
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, gin.H{"alert_id": item.ID}, nil
	})
}

func serviceRequestContext(r *http.Request) requestcontext.RequestContext {
	return requestcontext.RequestContext{
		CorrelationID: middleware.CorrelationID(r),
		RequestID:     middleware.RequestID(r),
		SourceService: "vms-engine",
		IP:            middleware.ClientIP(r),
		UserAgent:     r.UserAgent(),
	}.Normalize()
}

func optionalStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
