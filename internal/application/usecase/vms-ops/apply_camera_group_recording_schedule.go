package vmsops

import (
	"context"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

type CameraGroupRecordingScheduleBatchParams struct {
	ScheduleName  string
	ProfileID     uint64
	RetentionDays uint32
	Enabled       bool
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
	Status        string
}

type CameraGroupRecordingScheduleBatchResultItem struct {
	CameraID   uint64
	ScheduleID uint64
	Status     string
	Message    string
}

type CameraGroupRecordingScheduleBatchResult struct {
	GroupID uint64
	Total   uint32
	Created uint32
	Updated uint32
	Failed  uint32
	Items   []CameraGroupRecordingScheduleBatchResultItem
}

func (u Usecase) ApplyCameraGroupRecordingSchedule(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	groupID uint64,
	params CameraGroupRecordingScheduleBatchParams,
) (CameraGroupRecordingScheduleBatchResult, error) {
	if u.CameraGroups == nil || u.RecordingSchedules == nil {
		return CameraGroupRecordingScheduleBatchResult{}, interfaces.ErrUnavailable
	}
	if groupID == 0 || !isValidCameraGroupRecordingScheduleBatchParams(params) {
		return CameraGroupRecordingScheduleBatchResult{}, interfaces.ErrInvalidArgument
	}

	group, err := u.GetVisibleCameraGroup(ctx, rctx, groupID)
	if err != nil {
		return CameraGroupRecordingScheduleBatchResult{}, err
	}
	return u.applyCameraGroupRecordingSchedule(ctx, rctx, group, params)
}

func (u Usecase) applyCameraGroupRecordingSchedule(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	group cameragroupentity.CameraGroup,
	params CameraGroupRecordingScheduleBatchParams,
) (CameraGroupRecordingScheduleBatchResult, error) {
	groupID := group.ID
	groupDvrID, groupCameraIDs := group.DvrID, group.CameraIDs
	if groupDvrID == 0 || len(groupCameraIDs) == 0 {
		return CameraGroupRecordingScheduleBatchResult{}, interfaces.ErrNotFound
	}

	var matchingFallbackProfileID uint64
	var matchingFallbackRetentionDays uint32
	if params.ProfileID != 0 && u.RecordingPolicyBindings != nil {
		groupBindings, err := u.listRecordingPolicyBindingsByScope(ctx, rctx, bindingentity.ScopeCameraGroup, []uint64{groupID})
		if err != nil {
			return CameraGroupRecordingScheduleBatchResult{}, err
		}
		if groupBinding := groupBindings[groupID]; groupBinding != nil && groupBinding.RecordingPolicyID == params.ProfileID {
			matchingFallbackProfileID = groupBinding.RecordingPolicyID
			matchingFallbackRetentionDays = firstNonZero(groupBinding.RetentionDays, params.RetentionDays)
		}
	}

	groupCameraIDs = uniqueCameraGroupCameraIDs(groupCameraIDs)
	result := CameraGroupRecordingScheduleBatchResult{
		GroupID: groupID,
		Items:   make([]CameraGroupRecordingScheduleBatchResultItem, 0, len(groupCameraIDs)),
	}

	for _, cameraID := range groupCameraIDs {
		result.Total++

		list, _, err := u.RecordingSchedules.ListRecordingSchedules(ctx, rctx, recordingschedulerepo.ListFilter{
			CameraID: cameraID,
		}, pagination.Pagination{
			Page:    1,
			PerPage: 200,
			Sort:    "updated_at",
			Order:   "desc",
		})
		if err != nil {
			result.Failed++
			result.Items = append(result.Items, CameraGroupRecordingScheduleBatchResultItem{
				CameraID: cameraID,
				Status:   "error",
				Message:  err.Error(),
			})
			continue
		}
		matchingList, err := u.resolveRecordingSchedulesForMatching(ctx, rctx, list, matchingFallbackProfileID, matchingFallbackRetentionDays)
		if err != nil {
			result.Failed++
			result.Items = append(result.Items, CameraGroupRecordingScheduleBatchResultItem{
				CameraID: cameraID,
				Status:   "error",
				Message:  err.Error(),
			})
			continue
		}

		payload := recordingschedulerepo.Params{
			DvrID:         groupDvrID,
			CameraID:      cameraID,
			UserID:        rctx.UserID,
			ScheduleName:  strings.TrimSpace(params.ScheduleName),
			ProfileID:     0,
			RetentionDays: scheduleRetentionDaysForWrite(params.ProfileID, params.RetentionDays),
			Enabled:       params.Enabled,
			StartTime:     params.StartTime,
			EndTime:       params.EndTime,
			DaysOfWeek:    dedupeDays(params.DaysOfWeek),
			Status:        strings.ToLower(strings.TrimSpace(params.Status)),
		}

		if existing, ok := findCameraScheduleForApply(matchingList, params.ProfileID, payload.ScheduleName); ok {
			updated, updateErr := u.RecordingSchedules.UpdateRecordingSchedule(ctx, rctx, existing.ID, payload)
			if updateErr != nil {
				result.Failed++
				result.Items = append(result.Items, CameraGroupRecordingScheduleBatchResultItem{
					CameraID: cameraID,
					Status:   "error",
					Message:  updateErr.Error(),
				})
				continue
			}
			if err := u.syncRecordingScheduleBindingForWrite(ctx, rctx, updated.ID, params.ProfileID, params.RetentionDays); err != nil {
				result.Failed++
				result.Items = append(result.Items, CameraGroupRecordingScheduleBatchResultItem{
					CameraID: cameraID,
					Status:   "error",
					Message:  err.Error(),
				})
				continue
			}

			result.Updated++
			result.Items = append(result.Items, CameraGroupRecordingScheduleBatchResultItem{
				CameraID:   cameraID,
				ScheduleID: updated.ID,
				Status:     "updated",
			})
			continue
		}

		created, createErr := u.RecordingSchedules.CreateRecordingSchedule(ctx, rctx, payload)
		if createErr != nil {
			result.Failed++
			result.Items = append(result.Items, CameraGroupRecordingScheduleBatchResultItem{
				CameraID: cameraID,
				Status:   "error",
				Message:  createErr.Error(),
			})
			continue
		}
		if err := u.syncRecordingScheduleBindingForWrite(ctx, rctx, created.ID, params.ProfileID, params.RetentionDays); err != nil {
			result.Failed++
			result.Items = append(result.Items, CameraGroupRecordingScheduleBatchResultItem{
				CameraID: cameraID,
				Status:   "error",
				Message:  err.Error(),
			})
			continue
		}

		result.Created++
		result.Items = append(result.Items, CameraGroupRecordingScheduleBatchResultItem{
			CameraID:   cameraID,
			ScheduleID: created.ID,
			Status:     "created",
		})
	}

	if result.Created+result.Updated > 0 && params.ProfileID == 0 {
		if u.RecordingPolicyBindings != nil {
			if _, err := u.RecordingPolicyBindings.DeleteRecordingPolicyBinding(ctx, rctx, bindingentity.ScopeCameraGroup, groupID); err != nil {
				return CameraGroupRecordingScheduleBatchResult{}, err
			}
		}
	}

	return result, nil
}

func isValidCameraGroupRecordingScheduleBatchParams(params CameraGroupRecordingScheduleBatchParams) bool {
	if strings.TrimSpace(params.ScheduleName) == "" {
		return false
	}
	if strings.TrimSpace(params.StartTime) == "" || strings.TrimSpace(params.EndTime) == "" {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(params.Status))
	if status != "active" && status != "inactive" {
		return false
	}
	return len(dedupeDays(params.DaysOfWeek)) > 0
}

func findCameraScheduleForApply(
	items []recordingscheduleentity.RecordingSchedule,
	profileID uint64,
	scheduleName string,
) (recordingscheduleentity.RecordingSchedule, bool) {
	if profileID != 0 {
		for _, item := range items {
			if item.ProfileID == profileID {
				return item, true
			}
		}
	}

	normalizedName := strings.TrimSpace(scheduleName)
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item.ScheduleName), normalizedName) {
			return item, true
		}
	}
	return recordingscheduleentity.RecordingSchedule{}, false
}

func dedupeDays(items []uint32) []uint32 {
	out := make([]uint32, 0, len(items))
	seen := make(map[uint32]struct{}, len(items))
	for _, item := range items {
		if item < 1 || item > 7 {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func scheduleRetentionDaysForWrite(profileID uint64, retentionDays uint32) uint32 {
	return 0
}
