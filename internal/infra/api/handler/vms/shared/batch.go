package shared

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

// ReplayDvrBatch checks current access to the DVR and cameras described by a past batch result.
func ReplayDvrBatch(dvrID int64, usecase vmsops.Usecase) middleware.IdempotencyPolicy {
	return middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		var cached openapi.BatchOperationResponse
		if err := json.Unmarshal(body, &cached); err != nil || cached.Results == nil {
			return &middleware.HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "cached batch is unavailable"}
		}
		ids := make([]uint64, 0, len(cached.Results))
		for key, result := range cached.Results {
			if result.Status == "skipped" && result.Message != nil && (*result.Message == "camera_not_in_dvr" || *result.Message == "dvr_offline") {
				continue
			}
			id, err := strconv.ParseUint(key, 10, 64)
			if err != nil {
				return &middleware.HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "cached batch is unavailable"}
			}
			ids = append(ids, id)
		}
		return middleware.MapError(usecase.EnsureDvrCameraAccess(r.Context(), middleware.RequestContext(r), uint64(dvrID), ids))
	}}
}

func ToOpenAPIBatchResponse(r *http.Request, results map[uint64]vmsops.CameraOperationResult) openapi.BatchOperationResponse {
	out := openapi.BatchOperationResponse{
		Results: map[string]openapi.CameraOperationResult{},
	}
	if cid := middleware.CorrelationID(r); cid != "" {
		out.CorrelationId = &cid
	}
	if rid := middleware.RequestID(r); rid != "" {
		out.RequestId = &rid
	}

	for camID, res := range results {
		item := openapi.CameraOperationResult{
			Status: openapi.CameraOperationResultStatus(res.Status),
		}
		if res.Message != "" {
			msg := res.Message
			item.Message = &msg
		}
		if res.StreamID != "" {
			sid := res.StreamID
			item.StreamId = &sid
		}
		if res.EffectiveStreamType != "" {
			effective := openapi.CameraOperationResultEffectiveStreamType(res.EffectiveStreamType)
			item.EffectiveStreamType = &effective
		}
		if res.SessionID != 0 {
			v := int64(res.SessionID)
			item.SessionId = &v
		}
		if res.RecordingID != 0 {
			v := int64(res.RecordingID)
			item.RecordingId = &v
		}
		if res.ReplaySessionID != 0 {
			v := int64(res.ReplaySessionID)
			item.ReplaySessionId = &v
		}

		out.Results[strconv.FormatUint(camID, 10)] = item
	}
	return out
}
