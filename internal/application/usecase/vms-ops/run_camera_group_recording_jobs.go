package vmsops

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

const (
	bulkOperationKindCameraGroupRecordingSchedule = "camera_group_recording_schedule_batch_upsert"
	bulkOperationKindCameraGroupRecordingProfile  = "camera_group_recording_profile_apply"
)

type cameraGroupRecordingScheduleJobPayload struct {
	GroupID         uint64   `json:"group_id"`
	ScheduleName    string   `json:"schedule_name"`
	ProfileID       uint64   `json:"profile_id,omitempty"`
	RetentionDays   uint32   `json:"retention_days,omitempty"`
	Enabled         bool     `json:"enabled"`
	StartTime       string   `json:"start_time"`
	EndTime         string   `json:"end_time"`
	DaysOfWeek      []uint32 `json:"days_of_week"`
	Status          string   `json:"status"`
	ExpectedCameras uint32   `json:"expected_cameras"`
}

type cameraGroupRecordingProfileJobPayload struct {
	GroupID         uint64 `json:"group_id"`
	ProfileID       uint64 `json:"profile_id"`
	ExpectedCameras uint32 `json:"expected_cameras"`
}

func (u Usecase) RunCameraGroupRecordingScheduleJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	groupID uint64,
	params CameraGroupRecordingScheduleBatchParams,
) (bulkjobentity.Job, error) {
	if u.CameraGroups == nil || u.RecordingSchedules == nil || u.BulkOperationJobs == nil {
		return bulkjobentity.Job{}, interfaces.ErrUnavailable
	}
	if groupID == 0 || !isValidCameraGroupRecordingScheduleBatchParams(params) {
		return bulkjobentity.Job{}, interfaces.ErrInvalidArgument
	}

	job, group, err := u.startCameraGroupBulkOperationJob(ctx, rctx, bulkOperationKindCameraGroupRecordingSchedule, groupID, func(total uint32) any {
		return cameraGroupRecordingScheduleJobPayload{
			GroupID:         groupID,
			ScheduleName:    params.ScheduleName,
			ProfileID:       params.ProfileID,
			RetentionDays:   params.RetentionDays,
			Enabled:         params.Enabled,
			StartTime:       params.StartTime,
			EndTime:         params.EndTime,
			DaysOfWeek:      append([]uint32(nil), params.DaysOfWeek...),
			Status:          params.Status,
			ExpectedCameras: total,
		}
	})
	if err != nil {
		return bulkjobentity.Job{}, err
	}
	u.recordBulkOperationJobCreatedAudit(ctx, rctx, job, map[string]any{
		"group_id":       groupID,
		"schedule_name":  params.ScheduleName,
		"profile_id":     params.ProfileID,
		"retention_days": params.RetentionDays,
		"enabled":        params.Enabled,
		"start_time":     params.StartTime,
		"end_time":       params.EndTime,
		"days_of_week":   append([]uint32(nil), params.DaysOfWeek...),
		"status":         params.Status,
	})

	result, err := u.applyCameraGroupRecordingSchedule(ctx, rctx, group, params)
	if err != nil {
		if failErr := u.failBulkOperationJob(ctx, rctx, job.ID, err.Error()); failErr != nil {
			return bulkjobentity.Job{}, failErr
		}
		return bulkjobentity.Job{}, err
	}

	return u.completeCameraGroupRecordingJob(ctx, rctx, job.ID, result)
}

func (u Usecase) RunCameraGroupRecordingProfileApplyJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	groupID uint64,
	profileID uint64,
) (bulkjobentity.Job, error) {
	if u.CameraGroups == nil || u.RecordingSchedules == nil || u.RecordingPolicies == nil || u.BulkOperationJobs == nil {
		return bulkjobentity.Job{}, interfaces.ErrUnavailable
	}
	if groupID == 0 || profileID == 0 {
		return bulkjobentity.Job{}, interfaces.ErrInvalidArgument
	}

	job, group, err := u.startCameraGroupBulkOperationJob(ctx, rctx, bulkOperationKindCameraGroupRecordingProfile, groupID, func(total uint32) any {
		return cameraGroupRecordingProfileJobPayload{
			GroupID:         groupID,
			ProfileID:       profileID,
			ExpectedCameras: total,
		}
	})
	if err != nil {
		return bulkjobentity.Job{}, err
	}
	u.recordBulkOperationJobCreatedAudit(ctx, rctx, job, map[string]any{
		"group_id":   groupID,
		"profile_id": profileID,
	})

	result, err := u.applyRecordingProfileToCameraGroup(ctx, rctx, groupID, profileID, &group)
	if err != nil {
		if failErr := u.failBulkOperationJob(ctx, rctx, job.ID, err.Error()); failErr != nil {
			return bulkjobentity.Job{}, failErr
		}
		return bulkjobentity.Job{}, err
	}

	return u.completeCameraGroupRecordingJob(ctx, rctx, job.ID, result)
}

func (u Usecase) startCameraGroupBulkOperationJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	operationKind string,
	groupID uint64,
	payloadBuilder func(totalItems uint32) any,
) (bulkjobentity.Job, cameragroupentity.CameraGroup, error) {
	group, err := u.GetVisibleCameraGroup(ctx, rctx, groupID)
	if err != nil {
		return bulkjobentity.Job{}, cameragroupentity.CameraGroup{}, err
	}
	group.CameraIDs = uniqueCameraGroupCameraIDs(group.CameraIDs)
	if len(group.CameraIDs) == 0 {
		return bulkjobentity.Job{}, cameragroupentity.CameraGroup{}, interfaces.ErrNotFound
	}

	totalItems := uint32(len(group.CameraIDs))
	requestPayload, err := json.Marshal(payloadBuilder(totalItems))
	if err != nil {
		return bulkjobentity.Job{}, cameragroupentity.CameraGroup{}, err
	}

	items := make([]bulkjobrepo.CreateItemParams, 0, totalItems)
	for _, cameraID := range group.CameraIDs {
		items = append(items, bulkjobrepo.CreateItemParams{
			ResourceKind: bulkOperationResourceKindCamera,
			ResourceID:   cameraID,
		})
	}

	job, err := u.BulkOperationJobs.CreateBulkOperationJob(ctx, rctx, bulkjobrepo.CreateParams{
		OperationKind:  operationKind,
		ScopeKind:      bulkOperationScopeKindCameraGroup,
		ScopeID:        groupID,
		RequestPayload: string(requestPayload),
		Items:          items,
	})
	if err != nil {
		return bulkjobentity.Job{}, cameragroupentity.CameraGroup{}, err
	}

	now := u.now()
	job, err = u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, job.ID, bulkjobrepo.UpdateParams{
		Status:     stringPtr("running"),
		StartedAt:  &now,
		TotalItems: &totalItems,
	})
	if err != nil {
		return bulkjobentity.Job{}, cameragroupentity.CameraGroup{}, err
	}
	return job, group, nil
}

func (u Usecase) failBulkOperationJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	jobID uint64,
	message string,
) error {
	failedStatus := "failed"
	completedAt := u.now()
	_, err := u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, jobID, bulkjobrepo.UpdateParams{
		Status:        &failedStatus,
		StatusMessage: &message,
		CompletedAt:   &completedAt,
	})
	return err
}

func (u Usecase) completeBulkOperationJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	jobID uint64,
	processedItems uint32,
	succeededItems uint32,
	failedItems uint32,
	statusMessage string,
	includeItems bool,
) (bulkjobentity.Job, error) {
	finalStatus := "completed"
	if failedItems > 0 && succeededItems == 0 {
		finalStatus = "failed"
	} else if failedItems > 0 {
		finalStatus = "partial"
	}
	completedAt := u.now()

	return u.BulkOperationJobs.UpdateBulkOperationJob(ctx, rctx, jobID, bulkjobrepo.UpdateParams{
		Status:         &finalStatus,
		StatusMessage:  &statusMessage,
		ProcessedItems: &processedItems,
		SucceededItems: &succeededItems,
		FailedItems:    &failedItems,
		CompletedAt:    &completedAt,
		IncludeItems:   includeItems,
	})
}

func (u Usecase) completeCameraGroupRecordingJob(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	jobID uint64,
	result CameraGroupRecordingScheduleBatchResult,
) (bulkjobentity.Job, error) {
	items := make([]bulkjobrepo.ItemResult, 0, len(result.Items))
	for _, item := range result.Items {
		status := "completed"
		if item.Status == "error" {
			status = "failed"
		}
		items = append(items, bulkjobrepo.ItemResult{
			ResourceKind:  bulkOperationResourceKindCamera,
			ResourceID:    item.CameraID,
			Status:        status,
			ResultMessage: toCameraGroupRecordingScheduleJobItemMessage(item),
		})
	}
	processedAt := u.now()
	return u.BulkOperationJobs.CompleteBulkOperationJob(ctx, rctx, jobID, bulkjobrepo.CompleteParams{
		Items:         items,
		ProcessedAt:   processedAt,
		CompletedAt:   u.now(),
		StatusMessage: fmt.Sprintf("%d criada(s), %d atualizada(s) e %d falha(s).", result.Created, result.Updated, result.Failed),
		IncludeItems:  true,
	})
}

func toCameraGroupRecordingScheduleJobItemMessage(item CameraGroupRecordingScheduleBatchResultItem) string {
	if item.Message != "" {
		return item.Message
	}
	switch item.Status {
	case "created":
		if item.ScheduleID != 0 {
			return fmt.Sprintf("Agenda #%d criada.", item.ScheduleID)
		}
		return "Agenda criada."
	case "updated":
		if item.ScheduleID != 0 {
			return fmt.Sprintf("Agenda #%d atualizada.", item.ScheduleID)
		}
		return "Agenda atualizada."
	default:
		return ""
	}
}
