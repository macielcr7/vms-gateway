package cameragroups

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	cameragrouprepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/camera_group"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	bulkoperationjobsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/bulk_operation_jobs"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1VmsCameraGroups(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.list", "camera_groups.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		items, err := h.ctx.Deps.VmsUC.ListCameraGroups(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.CameraGroup, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPI(item))
		}
		return http.StatusOK, openapi.CameraGroupListResponse{Items: out}, nil
	})
}

func (h Handler) PostV1VmsCameraGroups(c *gin.Context) {
	policy := shared.ReplayCreatedResource(h.ctx.Deps.VmsUC.GetVisibleCameraGroup)
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.create", "camera_groups.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.camera_groups.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req openapi.CameraGroupUpsertRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := validateUpsertRequest(req); httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.VmsUC.CreateCameraGroup(r.Context(), middleware.RequestContext(r), cameragrouprepo.CreateParams{
				Name:           req.Name,
				DvrID:          uint64(req.DvrId),
				CameraIDs:      toUint64Slice(req.CameraIds),
				SharedWithRole: boolValue(req.SharedWithRole),
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusCreated, openapi.CameraGroupResponse{Data: toOpenAPI(item)}, nil
		}),
	)
}

func (h Handler) PatchV1VmsCameraGroupsGroupId(c *gin.Context, groupId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.update", "camera_groups.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
		}{GroupID: groupId}); httpErr != nil {
			return 0, nil, httpErr
		}

		var req openapi.CameraGroupUpsertRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := validateUpsertRequest(req); httpErr != nil {
			return 0, nil, httpErr
		}

		item, err := h.ctx.Deps.VmsUC.UpdateCameraGroup(r.Context(), middleware.RequestContext(r), uint64(groupId), cameragrouprepo.UpdateParams{
			Name:           req.Name,
			DvrID:          uint64(req.DvrId),
			CameraIDs:      toUint64Slice(req.CameraIds),
			SharedWithRole: boolValue(req.SharedWithRole),
		})
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.CameraGroupResponse{Data: toOpenAPI(item)}, nil
	})
}

func (h Handler) DeleteV1VmsCameraGroupsGroupId(c *gin.Context, groupId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.delete", "camera_groups.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
		}{GroupID: groupId}); httpErr != nil {
			return 0, nil, httpErr
		}

		deleted, err := h.ctx.Deps.VmsUC.DeleteCameraGroup(r.Context(), middleware.RequestContext(r), uint64(groupId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		if !deleted {
			return 0, nil, &middleware.HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
		}
		return http.StatusNoContent, nil, nil
	})
}

func (h Handler) GetV1VmsCameraGroupsGroupIdPolicyCoverage(c *gin.Context, groupId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.policy_coverage", "recording_schedules.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
		}{GroupID: groupId}); httpErr != nil {
			return 0, nil, httpErr
		}

		items, err := h.ctx.Deps.VmsUC.ListCameraGroupPolicyCoverage(r.Context(), middleware.RequestContext(r), uint64(groupId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.CameraGroupPolicyCoverageRow, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIPolicyCoverageRow(item))
		}
		return http.StatusOK, openapi.CameraGroupPolicyCoverageResponse{Items: out}, nil
	})
}

func (h Handler) PostV1VmsCameraGroupsGroupIdCameraBatchUpdate(c *gin.Context, groupId int64) {
	policy := h.replayGroupBatch(groupId)
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.camera_batch_update", "cameras.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.camera_groups.camera_batch_update", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
			}{GroupID: groupId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.CameraGroupBatchUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			patch, httpErr := validateBatchUpdateRequest(req)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			result, err := h.ctx.Deps.VmsUC.ApplyCameraGroupPatch(r.Context(), middleware.RequestContext(r), uint64(groupId), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.CameraGroupBatchUpdateResponse{Data: toOpenAPIBatchUpdateResult(result)}, nil
		}),
	)
}

func (h Handler) PostV1VmsCameraGroupsGroupIdCameraBatchUpdateJobs(c *gin.Context, groupId int64) {
	policy := shared.ReplayResource(groupId, h.ctx.Deps.VmsUC.GetVisibleCameraGroup)
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.camera_batch_update_jobs.create", "cameras.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.camera_groups.camera_batch_update_jobs.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
			}{GroupID: groupId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.CameraGroupBatchUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			patch, httpErr := validateBatchUpdateRequest(req)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			job, err := h.ctx.Deps.VmsUC.RunCameraGroupPatchJob(r.Context(), middleware.RequestContext(r), uint64(groupId), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.BulkOperationJobResponse{Data: bulkoperationjobsh.ToOpenAPIBulkOperationJob(job)}, nil
		}),
	)
}

func (h Handler) PostV1VmsCameraGroupsGroupIdRecordingScheduleBatchUpsert(c *gin.Context, groupId int64) {
	policy := h.replayGroupBatch(groupId)
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.recording_schedule_batch_upsert", "recording_schedules.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.camera_groups.recording_schedule_batch_upsert", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
			}{GroupID: groupId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.CameraGroupRecordingScheduleBatchUpsertRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			params, httpErr := validateRecordingScheduleBatchUpsertRequest(req)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			result, err := h.ctx.Deps.VmsUC.ApplyCameraGroupRecordingSchedule(r.Context(), middleware.RequestContext(r), uint64(groupId), params)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.CameraGroupRecordingScheduleBatchUpsertResponse{
				Data: toOpenAPIRecordingScheduleBatchResult(result),
			}, nil
		}),
	)
}

func (h Handler) PostV1VmsCameraGroupsGroupIdRecordingScheduleBatchUpsertJobs(c *gin.Context, groupId int64) {
	policy := shared.ReplayResource(groupId, h.ctx.Deps.VmsUC.GetVisibleCameraGroup)
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.recording_schedule_batch_upsert_jobs.create", "recording_schedules.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.camera_groups.recording_schedule_batch_upsert_jobs.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
			}{GroupID: groupId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.CameraGroupRecordingScheduleBatchUpsertRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			params, httpErr := validateRecordingScheduleBatchUpsertRequest(req)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			job, err := h.ctx.Deps.VmsUC.RunCameraGroupRecordingScheduleJob(r.Context(), middleware.RequestContext(r), uint64(groupId), params)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.BulkOperationJobResponse{Data: bulkoperationjobsh.ToOpenAPIBulkOperationJob(job)}, nil
		}),
	)
}

func (h Handler) PostV1VmsCameraGroupsGroupIdRecordingProfileApply(c *gin.Context, groupId int64) {
	policy := h.replayGroupBatch(groupId)
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.recording_profile_apply", "recording_schedules.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.camera_groups.recording_profile_apply", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
			}{GroupID: groupId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.CameraGroupRecordingProfileApplyRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(struct {
				ProfileID int64 `json:"profile_id" valid:"required~must be greater than 0,positive"`
			}{ProfileID: req.ProfileId}); httpErr != nil {
				return 0, nil, httpErr
			}

			result, err := h.ctx.Deps.VmsUC.ApplyRecordingProfileToCameraGroup(r.Context(), middleware.RequestContext(r), uint64(groupId), uint64(req.ProfileId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.CameraGroupRecordingScheduleBatchUpsertResponse{
				Data: toOpenAPIRecordingScheduleBatchResult(result),
			}, nil
		}),
	)
}

func (h Handler) PostV1VmsCameraGroupsGroupIdRecordingProfileApplyJobs(c *gin.Context, groupId int64) {
	policy := shared.ReplayResource(groupId, h.ctx.Deps.VmsUC.GetVisibleCameraGroup)
	h.ctx.ServeAuthJSON(c, "gateway.camera_groups.recording_profile_apply_jobs.create", "recording_schedules.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.camera_groups.recording_profile_apply_jobs.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				GroupID int64 `json:"group_id" valid:"required~must be greater than 0,positive"`
			}{GroupID: groupId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.CameraGroupRecordingProfileApplyRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(struct {
				ProfileID int64 `json:"profile_id" valid:"required~must be greater than 0,positive"`
			}{ProfileID: req.ProfileId}); httpErr != nil {
				return 0, nil, httpErr
			}

			job, err := h.ctx.Deps.VmsUC.RunCameraGroupRecordingProfileApplyJob(r.Context(), middleware.RequestContext(r), uint64(groupId), uint64(req.ProfileId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.BulkOperationJobResponse{Data: bulkoperationjobsh.ToOpenAPIBulkOperationJob(job)}, nil
		}),
	)
}

func (h Handler) replayGroupBatch(groupID int64) middleware.IdempotencyPolicy {
	return middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		rctx := middleware.RequestContext(r)
		group, err := h.ctx.Deps.VmsUC.GetVisibleCameraGroup(r.Context(), rctx, uint64(groupID))
		if err != nil {
			return middleware.MapError(err)
		}
		var cached struct {
			Data struct {
				Items []struct {
					CameraID uint64 `json:"camera_id"`
				} `json:"items"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &cached); err != nil || cached.Data.Items == nil {
			return &middleware.HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "cached camera group result is unavailable"}
		}
		members := make(map[uint64]struct{}, len(group.CameraIDs))
		for _, id := range group.CameraIDs {
			members[id] = struct{}{}
		}
		cameraIDs := make([]uint64, 0, len(cached.Data.Items))
		for _, item := range cached.Data.Items {
			if _, ok := members[item.CameraID]; !ok {
				return middleware.MapError(interfaces.ErrNotFound)
			}
			cameraIDs = append(cameraIDs, item.CameraID)
		}
		return middleware.MapError(h.ctx.Deps.VmsUC.EnsureDvrCameraAccess(r.Context(), rctx, group.DvrID, cameraIDs))
	}}
}

func validateUpsertRequest(req openapi.CameraGroupUpsertRequest) *middleware.HTTPError {
	if httpErr := shared.ValidateStruct(struct {
		Name  string `json:"name" valid:"required~name is required"`
		DvrID int64  `json:"dvr_id" valid:"required~must be greater than 0,positive"`
	}{Name: req.Name, DvrID: req.DvrId}); httpErr != nil {
		return httpErr
	}
	if len(req.CameraIds) == 0 {
		return &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "camera_ids is required"}
	}
	for _, cameraID := range req.CameraIds {
		if cameraID <= 0 {
			return &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "camera_ids must contain positive ids"}
		}
	}
	return nil
}

func toOpenAPI(item cameragroupentity.CameraGroup) openapi.CameraGroup {
	out := openapi.CameraGroup{
		Id:             int64(item.ID),
		Name:           item.Name,
		OwnerUserId:    int64(item.OwnerUserID),
		DvrId:          int64(item.DvrID),
		CameraIds:      toInt64Slice(item.CameraIDs),
		SharedWithRole: item.SharedWithRole,
		CreatedAt:      item.CreatedAt,
		UpdatedAt:      item.UpdatedAt,
	}
	if item.RecordingPolicySummary != nil {
		out.RecordingPolicySummary = toOpenAPIRecordingPolicySummary(*item.RecordingPolicySummary)
	}
	if item.SharedRoleID != 0 {
		value := int64(item.SharedRoleID)
		out.SharedRoleId = &value
	}
	return out
}

func toOpenAPIRecordingPolicySummary(summary cameragroupentity.RecordingPolicySummary) *openapi.CameraGroupRecordingPolicySummary {
	out := openapi.CameraGroupRecordingPolicySummary{
		Kind:           openapi.CameraGroupRecordingPolicySummaryKind(summary.Kind),
		MatchedCameras: int(summary.MatchedCameras),
		TotalCameras:   int(summary.TotalCameras),
	}
	if summary.ProfileID != 0 {
		value := int64(summary.ProfileID)
		out.ProfileId = &value
	}
	if strings.TrimSpace(summary.ProfileName) != "" {
		out.ProfileName = &summary.ProfileName
	}
	if strings.TrimSpace(summary.ScheduleName) != "" {
		out.ScheduleName = &summary.ScheduleName
	}
	if summary.RetentionDays != 0 {
		value := int(summary.RetentionDays)
		out.RetentionDays = &value
	}
	return &out
}

func toOpenAPIPolicyCoverageRow(row cameragroupentity.RecordingPolicyCoverageRow) openapi.CameraGroupPolicyCoverageRow {
	out := openapi.CameraGroupPolicyCoverageRow{
		CameraId:      int64(row.CameraID),
		CameraName:    row.CameraName,
		CameraStatus:  openapi.CameraGroupPolicyCoverageRowCameraStatus(row.CameraStatus),
		PolicyKind:    openapi.CameraGroupPolicyCoverageRowPolicyKind(row.PolicyKind),
		PolicySource:  openapi.CameraGroupPolicyCoverageRowPolicySource(row.PolicySource),
		ScheduleCount: int(row.ScheduleCount),
	}
	if row.Channel != 0 {
		value := int(row.Channel)
		out.Channel = &value
	}
	if row.ProfileID != 0 {
		value := int64(row.ProfileID)
		out.ProfileId = &value
	}
	if strings.TrimSpace(row.ProfileName) != "" {
		out.ProfileName = &row.ProfileName
	}
	if strings.TrimSpace(row.ScheduleName) != "" {
		out.ScheduleName = &row.ScheduleName
	}
	if row.RetentionDays != 0 {
		value := int(row.RetentionDays)
		out.RetentionDays = &value
	}
	if row.HasSchedule {
		enabled := row.Enabled
		out.Enabled = &enabled
		if strings.TrimSpace(row.ScheduleStatus) != "" {
			status := openapi.CameraGroupPolicyCoverageRowScheduleStatus(row.ScheduleStatus)
			out.ScheduleStatus = &status
		}
		if !row.NextRunTime.IsZero() {
			value := row.NextRunTime
			out.NextRunTime = &value
		}
	}
	return out
}

func toOpenAPIBatchUpdateResult(result vmsops.CameraBatchUpdateResult) openapi.CameraGroupBatchUpdateResult {
	items := make([]openapi.CameraGroupBatchUpdateItem, 0, len(result.Items))
	for _, item := range result.Items {
		out := openapi.CameraGroupBatchUpdateItem{
			CameraId: int64(item.CameraID),
			Status:   openapi.CameraGroupBatchUpdateItemStatus(item.Status),
		}
		if strings.TrimSpace(item.Message) != "" {
			out.Message = &item.Message
		}
		items = append(items, out)
	}

	return openapi.CameraGroupBatchUpdateResult{
		GroupId: int64(result.GroupID),
		Total:   int(result.Total),
		Updated: int(result.Updated),
		Failed:  int(result.Failed),
		Items:   items,
	}
}

func toOpenAPIRecordingScheduleBatchResult(result vmsops.CameraGroupRecordingScheduleBatchResult) openapi.CameraGroupRecordingScheduleBatchUpsertResult {
	items := make([]openapi.CameraGroupRecordingScheduleBatchUpsertItem, 0, len(result.Items))
	for _, item := range result.Items {
		out := openapi.CameraGroupRecordingScheduleBatchUpsertItem{
			CameraId: int64(item.CameraID),
			Status:   openapi.CameraGroupRecordingScheduleBatchUpsertItemStatus(item.Status),
		}
		if item.ScheduleID != 0 {
			value := int64(item.ScheduleID)
			out.ScheduleId = &value
		}
		if strings.TrimSpace(item.Message) != "" {
			out.Message = &item.Message
		}
		items = append(items, out)
	}

	return openapi.CameraGroupRecordingScheduleBatchUpsertResult{
		GroupId: int64(result.GroupID),
		Total:   int(result.Total),
		Created: int(result.Created),
		Updated: int(result.Updated),
		Failed:  int(result.Failed),
		Items:   items,
	}
}

func validateBatchUpdateRequest(req openapi.CameraGroupBatchUpdateRequest) (cameraentity.CameraPatch, *middleware.HTTPError) {
	patch := cameraentity.CameraPatch{
		RecordingEnabled:        req.RecordingEnabled,
		StreamingEnabled:        req.StreamingEnabled,
		ContinuousStreamEnabled: req.ContinuousStreamEnabled,
	}

	if req.Status != nil {
		status := strings.ToLower(strings.TrimSpace(string(*req.Status)))
		if httpErr := shared.ValidateStruct(struct {
			Status string `json:"status" valid:"required~must be one of active/inactive/error/offline,in(active|inactive|error|offline)"`
		}{Status: status}); httpErr != nil {
			return cameraentity.CameraPatch{}, httpErr
		}
		value := cameraentity.CameraStatus(status)
		patch.Status = &value
	}

	if !hasAnyBatchUpdateField(patch) {
		return cameraentity.CameraPatch{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "at least one field must be provided"}
	}

	return patch, nil
}

func validateRecordingScheduleBatchUpsertRequest(req openapi.CameraGroupRecordingScheduleBatchUpsertRequest) (vmsops.CameraGroupRecordingScheduleBatchParams, *middleware.HTTPError) {
	params := vmsops.CameraGroupRecordingScheduleBatchParams{
		ScheduleName:  strings.TrimSpace(req.ScheduleName),
		RetentionDays: uint32Value(req.RetentionDays),
		Enabled:       req.Enabled,
		StartTime:     normalizeClock(req.StartTime),
		EndTime:       normalizeClock(req.EndTime),
		DaysOfWeek:    toUint32SliceFromInt(req.DaysOfWeek),
		Status:        strings.ToLower(strings.TrimSpace(string(req.Status))),
	}

	if httpErr := shared.ValidateStruct(struct {
		ScheduleName string `json:"schedule_name" valid:"required,stringlength(1|100)"`
		Status       string `json:"status" valid:"required,in(active|inactive)"`
	}{ScheduleName: params.ScheduleName, Status: params.Status}); httpErr != nil {
		return vmsops.CameraGroupRecordingScheduleBatchParams{}, httpErr
	}
	if err := validateClock(params.StartTime); err != nil {
		return vmsops.CameraGroupRecordingScheduleBatchParams{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: err.Error()}
	}
	if err := validateClock(params.EndTime); err != nil {
		return vmsops.CameraGroupRecordingScheduleBatchParams{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: err.Error()}
	}
	if len(params.DaysOfWeek) == 0 {
		return vmsops.CameraGroupRecordingScheduleBatchParams{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "days_of_week is required"}
	}
	if params.RetentionDays > 3650 {
		return vmsops.CameraGroupRecordingScheduleBatchParams{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "retention_days must be less than or equal to 3650"}
	}
	return params, nil
}

func hasAnyBatchUpdateField(patch cameraentity.CameraPatch) bool {
	return patch.Status != nil ||
		patch.RecordingEnabled != nil ||
		patch.StreamingEnabled != nil ||
		patch.ContinuousStreamEnabled != nil
}

func toUint64Slice(items []int64) []uint64 {
	out := make([]uint64, 0, len(items))
	for _, item := range items {
		if item > 0 {
			out = append(out, uint64(item))
		}
	}
	return out
}

func toInt64Slice(items []uint64) []int64 {
	out := make([]int64, 0, len(items))
	for _, item := range items {
		out = append(out, int64(item))
	}
	return out
}

func boolValue(value *bool) bool {
	return value != nil && *value
}

func uint32Value(value *int) uint32 {
	if value == nil || *value <= 0 {
		return 0
	}
	return uint32(*value)
}

func normalizeClock(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) == len("15:04") {
		return trimmed + ":00"
	}
	return trimmed
}

func validateClock(value string) error {
	_, err := time.Parse("15:04:05", value)
	return err
}

func toUint32SliceFromInt(items []int) []uint32 {
	out := make([]uint32, 0, len(items))
	seen := make(map[uint32]struct{}, len(items))
	for _, item := range items {
		if item < 1 || item > 7 {
			continue
		}
		value := uint32(item)
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
