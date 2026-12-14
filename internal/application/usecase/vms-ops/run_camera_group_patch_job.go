package vmsops

import (
	"context"
	"encoding/json"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

const (
	bulkOperationKindCameraGroupPatch = "camera_group_camera_batch_update"
	bulkOperationScopeKindCameraGroup = "camera_group"
	bulkOperationResourceKindCamera   = "camera"
)

func (u Usecase) RunCameraGroupPatchJob(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64, patch cameraentity.CameraPatch) (bulkjobentity.Job, error) {
	if u.CameraGroups == nil || u.Cameras == nil || u.BulkOperationJobs == nil {
		return bulkjobentity.Job{}, interfaces.ErrUnavailable
	}
	if groupID == 0 || isEmptyCameraPatch(patch) {
		return bulkjobentity.Job{}, interfaces.ErrInvalidArgument
	}

	cameraIDs, err := u.resolveCameraGroupCameraIDs(ctx, rctx, groupID)
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	requestPayload, err := json.Marshal(toCameraGroupPatchJobPayload(groupID, patch))
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	items := make([]bulkjobrepo.CreateItemParams, 0, len(cameraIDs))
	for _, cameraID := range cameraIDs {
		items = append(items, bulkjobrepo.CreateItemParams{
			ResourceKind: bulkOperationResourceKindCamera,
			ResourceID:   cameraID,
		})
	}

	job, err := u.BulkOperationJobs.CreateBulkOperationJob(ctx, rctx, bulkjobrepo.CreateParams{
		OperationKind:  bulkOperationKindCameraGroupPatch,
		ScopeKind:      bulkOperationScopeKindCameraGroup,
		ScopeID:        groupID,
		RequestPayload: string(requestPayload),
		Items:          items,
	})
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	now := u.now()
	totalItems := uint32(len(cameraIDs))
	if _, err := u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
		Status:     stringPtr("running"),
		StartedAt:  &now,
		TotalItems: &totalItems,
	}); err != nil {
		return bulkjobentity.Job{}, err
	}
	job.TotalItems = totalItems
	u.recordBulkOperationJobCreatedAudit(ctx, rctx, job, map[string]any{
		"group_id":       groupID,
		"resource_count": len(cameraIDs),
		"patched_fields": sortedMapKeys(toCameraGroupPatchJobPayload(groupID, patch).Patch),
	})

	result, err := u.applyCameraPatchToIDs(ctx, rctx, groupID, cameraIDs, patch)
	if err != nil {
		return bulkjobentity.Job{}, err
	}

	processedAt := u.now()
	for _, item := range result.Items {
		status := "completed"
		if item.Status == "error" {
			status = "failed"
		}
		if _, err := u.BulkOperationJobs.UpdateBulkOperationJobItem(ctx, rctx, job.ID, bulkOperationResourceKindCamera, item.CameraID, bulkjobrepo.UpdateItemParams{
			Status:        status,
			ResultMessage: item.Message,
			ProcessedAt:   &processedAt,
		}); err != nil {
			return bulkjobentity.Job{}, err
		}
	}

	finalStatus := "completed"
	if result.Failed > 0 && result.Updated == 0 {
		finalStatus = "failed"
	} else if result.Failed > 0 {
		finalStatus = "partial"
	}
	completedAt := u.now()
	processedItems := result.Total
	succeededItems := result.Updated
	failedItems := result.Failed

	return u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
		Status:         &finalStatus,
		ProcessedItems: &processedItems,
		SucceededItems: &succeededItems,
		FailedItems:    &failedItems,
		CompletedAt:    &completedAt,
		IncludeItems:   true,
	})
}

type cameraGroupPatchJobPayload struct {
	GroupID uint64         `json:"group_id"`
	Patch   map[string]any `json:"patch"`
}

func toCameraGroupPatchJobPayload(groupID uint64, patch cameraentity.CameraPatch) cameraGroupPatchJobPayload {
	values := make(map[string]any)
	if patch.Status != nil {
		values["status"] = string(*patch.Status)
	}
	if patch.RecordingEnabled != nil {
		values["recording_enabled"] = *patch.RecordingEnabled
	}
	if patch.StreamingEnabled != nil {
		values["streaming_enabled"] = *patch.StreamingEnabled
	}
	if patch.ContinuousStreamEnabled != nil {
		values["continuous_stream_enabled"] = *patch.ContinuousStreamEnabled
	}
	return cameraGroupPatchJobPayload{
		GroupID: groupID,
		Patch:   values,
	}
}

func stringPtr(value string) *string {
	return &value
}
