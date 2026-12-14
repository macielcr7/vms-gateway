package recordingschedules

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	recordingrecoveryrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_recovery"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func (h Handler) GetV1VmsRecordingRecovery(c *gin.Context, p openapi.GetV1VmsRecordingRecoveryParams) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_recovery.get", "recording_schedules.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if !hasRecordingRecoveryPermissions(h.ctx, r, "recordings.read", "replays.read") {
			return 0, nil, middleware.MapError(interfaces.ErrForbidden)
		}
		if httpErr := validateRecoveryQuery(r.URL.Query()); httpErr != nil {
			return 0, nil, httpErr
		}
		scope := recordingrecoveryrepo.Scope(p.Scope)
		targetID := uint64(0)
		if p.TargetId != nil {
			if *p.TargetId < 0 {
				return 0, nil, invalidRecoveryRequest("target_id must be zero for global or greater than zero for another scope")
			}
			targetID = uint64(*p.TargetId)
		}
		if scope != recordingrecoveryrepo.ScopeGlobal && targetID == 0 {
			return 0, nil, invalidRecoveryRequest("target_id must be greater than zero for this scope")
		}
		if scope == recordingrecoveryrepo.ScopeGlobal && targetID != 0 {
			return 0, nil, invalidRecoveryRequest("target_id must be zero for the global scope")
		}

		report, err := h.ctx.Deps.VmsUC.GetRecordingRecovery(r.Context(), middleware.RequestContext(r), scope, targetID)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, toOpenAPIRecovery(report), nil
	})
}

func (h Handler) PutV1VmsRecordingRecovery(c *gin.Context) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		params, httpErr := decodeRecoveryUpdateRequest(bytes.NewReader(body))
		if httpErr != nil {
			return httpErr
		}
		report, err := h.ctx.Deps.VmsUC.GetRecordingRecovery(r.Context(), middleware.RequestContext(r), params.Scope, params.TargetID)
		if err != nil {
			return middleware.MapError(err)
		}
		if report.CondominiumID != params.CondominiumID || report.DVRID != params.DVRID {
			return recoveryConflict()
		}
		return nil
	}}
	h.ctx.ServeAuthJSON(c, "gateway.recording_recovery.update", "media_conversion_config.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if !hasRecordingRecoveryPermissions(h.ctx, r, "recording_schedules.read", "recordings.read", "replays.read", "replays.write") {
			return 0, nil, middleware.MapError(interfaces.ErrForbidden)
		}
		if middleware.RequestContext(r).UserID == 0 {
			return 0, nil, middleware.MapError(interfaces.ErrForbidden)
		}
		return middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.recording_recovery.update", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			rctx := middleware.RequestContext(r)
			params, httpErr := decodeRecoveryUpdateRequest(r.Body)
			if httpErr != nil {
				return 0, nil, httpErr
			}
			report, err := h.ctx.Deps.VmsUC.UpdateRecordingRecovery(r.Context(), rctx, params)
			if err != nil {
				if errors.Is(err, interfaces.ErrConflict) {
					return 0, nil, recoveryConflict()
				}
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, toOpenAPIRecovery(report), nil
		})(r)
	})
}

func hasRecordingRecoveryPermissions(ctx *shared.Context, r *http.Request, permissions ...string) bool {
	for _, permission := range permissions {
		if !ctx.HasOptionalPermission(r, permission) {
			return false
		}
	}
	return true
}

func validateRecoveryQuery(query url.Values) *middleware.HTTPError {
	for name, values := range query {
		if (name != "scope" && name != "target_id") || len(values) != 1 {
			return invalidRecoveryRequest("only one scope and target_id query parameter are allowed")
		}
	}
	if len(query["scope"]) != 1 {
		return invalidRecoveryRequest("scope is required")
	}
	return nil
}

func decodeRecoveryUpdateRequest(body io.Reader) (recordingrecoveryrepo.UpdateParams, *middleware.HTTPError) {
	var req openapi.RecordingRecoveryUpdateRequest
	if httpErr := shared.DecodeJSON(body, &req); httpErr != nil {
		return recordingrecoveryrepo.UpdateParams{}, httpErr
	}
	return validateRecoveryUpdateRequest(req)
}

func validateRecoveryUpdateRequest(req openapi.RecordingRecoveryUpdateRequest) (recordingrecoveryrepo.UpdateParams, *middleware.HTTPError) {
	scope := recordingrecoveryrepo.Scope(req.Scope)
	mode := recordingrecoveryrepo.Mode(req.Mode)
	if req.TargetId <= 0 || req.CondominiumId < 0 || req.DvrId < 0 || req.Revision < 0 || req.MaxSeconds < 0 || req.MaxSeconds > 3600 {
		return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("recovery IDs, revision, and max_seconds are outside their allowed range")
	}
	params := recordingrecoveryrepo.UpdateParams{
		Scope:         scope,
		TargetID:      uint64(req.TargetId),
		CondominiumID: uint64(req.CondominiumId),
		DVRID:         uint64(req.DvrId),
		Mode:          mode,
		MaxSeconds:    uint32(req.MaxSeconds),
		Revision:      uint64(req.Revision),
	}
	if scope == recordingrecoveryrepo.ScopeGlobal {
		return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("global recording recovery settings are read-only")
	}
	if scope != recordingrecoveryrepo.ScopeCondominium && scope != recordingrecoveryrepo.ScopeDVR && scope != recordingrecoveryrepo.ScopeCamera {
		return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("scope must be condominium, dvr, or camera")
	}
	switch mode {
	case recordingrecoveryrepo.ModeInherit, recordingrecoveryrepo.ModeDisabled:
		if params.MaxSeconds != 0 {
			return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("max_seconds must be zero when mode is inherit or disabled")
		}
	case recordingrecoveryrepo.ModeEnabled:
		if params.MaxSeconds < 1 || params.MaxSeconds > 3600 {
			return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("max_seconds must be between 1 and 3600 when mode is enabled")
		}
	default:
		return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("mode must be inherit, enabled, or disabled")
	}
	switch scope {
	case recordingrecoveryrepo.ScopeCondominium:
		if params.CondominiumID != params.TargetID || params.DVRID != 0 {
			return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("condominium scope requires condominium_id=target_id and dvr_id=0")
		}
	case recordingrecoveryrepo.ScopeDVR:
		if params.DVRID != params.TargetID {
			return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("dvr scope requires dvr_id=target_id")
		}
	case recordingrecoveryrepo.ScopeCamera:
		if params.DVRID == 0 {
			return recordingrecoveryrepo.UpdateParams{}, invalidRecoveryRequest("camera scope requires a positive dvr_id")
		}
	}
	return params, nil
}

func recoveryText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toOpenAPIRecovery(report recordingrecoveryrepo.Report) openapi.RecordingRecoveryResponse {
	return openapi.RecordingRecoveryResponse{
		Allowed:         report.Allowed,
		Attempts24h:     int64(report.Attempts24h),
		Available:       int64(report.Available),
		AvgSeconds24h:   int64(report.AvgSeconds24h),
		CapacityVisible: report.CapacityVisible, DvrBusy: report.DVRBusy, RecoveryBlocked: report.RecoveryBlocked,
		LastConclusiveState: recoveryText(report.LastConclusiveState), LastConclusiveObservedAt: report.LastConclusiveObservedAt,
		StorageState: recoveryText(report.StorageState), StorageObservedAt: report.StorageObservedAt,
		CondominiumId:       int64(report.CondominiumID),
		ConversionEnabled:   report.ConversionEnabled,
		DvrId:               int64(report.DVRID),
		EffectiveMaxSeconds: int64(report.EffectiveMaxSeconds),
		EffectiveMode:       openapi.RecordingRecoveryEffectiveMode(report.EffectiveMode),
		EffectiveSource:     openapi.RecordingRecoveryEffectiveSource(report.EffectiveSource),
		Failed24h:           int64(report.Failed24h),
		MaxSeconds:          int64(report.MaxSeconds),
		Mode:                openapi.RecordingRecoveryMode(report.Mode),
		Queued:              int64(report.Queued),
		Recovered24h:        int64(report.Recovered24h),
		Restricted:          report.Restricted,
		Revision:            int64(report.Revision),
		Running:             int64(report.Running),
		RuntimeKnown:        report.RuntimeKnown,
		SchedulerLimit:      int64(report.SchedulerLimit),
		SchedulerMaxSeconds: int64(report.SchedulerMaxSeconds),
		Scope:               openapi.RecordingRecoveryResponseScope(report.Scope),
		TargetId:            int64(report.TargetID),
		TargetName:          report.TargetName,
	}
}

func invalidRecoveryRequest(message string) *middleware.HTTPError {
	return &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: message}
}

func recoveryConflict() *middleware.HTTPError {
	return &middleware.HTTPError{
		Status:  http.StatusConflict,
		Code:    "conflict",
		Message: "recording recovery settings changed; reload before updating",
	}
}
