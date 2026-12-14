package vmsops

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	bindingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy_binding"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

type RecordingProfileApplyCameraResult struct {
	Operation string
	Schedule  recordingscheduleentity.RecordingSchedule
}

func (u Usecase) ListRecordingProfiles(ctx context.Context, rctx requestcontext.RequestContext) ([]recordingprofile.Profile, error) {
	items, err := u.loadRecordingProfiles(ctx, rctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	return items, nil
}

func (u Usecase) CreateRecordingProfile(ctx context.Context, rctx requestcontext.RequestContext, input recordingprofile.Params) (recordingprofile.Profile, error) {
	params, err := recordingprofile.NewParams(input)
	if err != nil {
		return recordingprofile.Profile{}, interfaces.ErrInvalidArgument
	}

	items, err := u.loadRecordingProfiles(ctx, rctx)
	if err != nil {
		return recordingprofile.Profile{}, err
	}
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item.Name), params.Name) {
			return recordingprofile.Profile{}, interfaces.ErrConflict
		}
	}

	now := u.now()
	item := recordingprofile.Profile{
		ID:            recordingprofile.NextID(items),
		Name:          params.Name,
		Description:   params.Description,
		Enabled:       params.Enabled,
		Status:        params.Status,
		RetentionDays: params.RetentionDays,
		StartTime:     params.StartTime,
		EndTime:       params.EndTime,
		DaysOfWeek:    append([]uint32(nil), params.DaysOfWeek...),
		CreatedBy:     rctx.UserID,
		UpdatedBy:     rctx.UserID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	items = append(items, item)
	if err := u.storeRecordingProfiles(ctx, rctx, items); err != nil {
		return recordingprofile.Profile{}, err
	}
	u.recordVMSAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       auditActionRecordingProfileCreated,
		ResourceType: "recording_profile",
		ResourceID:   item.ID,
		DetailsJSON: mustMarshalVMSAuditDetails(map[string]any{
			"profile_id":     item.ID,
			"name":           item.Name,
			"enabled":        item.Enabled,
			"status":         item.Status,
			"retention_days": item.RetentionDays,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return item, nil
}

func (u Usecase) UpdateRecordingProfile(ctx context.Context, rctx requestcontext.RequestContext, profileID uint64, input recordingprofile.Params) (recordingprofile.Profile, error) {
	if profileID == 0 {
		return recordingprofile.Profile{}, interfaces.ErrInvalidArgument
	}

	params, err := recordingprofile.NewParams(input)
	if err != nil {
		return recordingprofile.Profile{}, interfaces.ErrInvalidArgument
	}

	items, err := u.loadRecordingProfiles(ctx, rctx)
	if err != nil {
		return recordingprofile.Profile{}, err
	}

	current, index, ok := recordingprofile.FindByID(items, profileID)
	if !ok {
		return recordingprofile.Profile{}, interfaces.ErrNotFound
	}

	for _, item := range items {
		if item.ID == profileID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.Name), params.Name) {
			return recordingprofile.Profile{}, interfaces.ErrConflict
		}
	}

	current.Name = params.Name
	current.Description = params.Description
	current.Enabled = params.Enabled
	current.Status = params.Status
	current.RetentionDays = params.RetentionDays
	current.StartTime = params.StartTime
	current.EndTime = params.EndTime
	current.DaysOfWeek = append([]uint32(nil), params.DaysOfWeek...)
	current.UpdatedBy = rctx.UserID
	current.UpdatedAt = u.now()
	items[index] = current

	if err := u.storeRecordingProfiles(ctx, rctx, items); err != nil {
		return recordingprofile.Profile{}, err
	}
	u.recordVMSAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       auditActionRecordingProfileUpdated,
		ResourceType: "recording_profile",
		ResourceID:   current.ID,
		DetailsJSON: mustMarshalVMSAuditDetails(map[string]any{
			"profile_id":     current.ID,
			"name":           current.Name,
			"enabled":        current.Enabled,
			"status":         current.Status,
			"retention_days": current.RetentionDays,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return current, nil
}

func (u Usecase) DeleteRecordingProfile(ctx context.Context, rctx requestcontext.RequestContext, profileID uint64) (bool, error) {
	if profileID == 0 {
		return false, interfaces.ErrInvalidArgument
	}

	items, err := u.loadRecordingProfiles(ctx, rctx)
	if err != nil {
		return false, err
	}

	_, index, ok := recordingprofile.FindByID(items, profileID)
	if !ok {
		return false, nil
	}
	current := items[index]

	nextItems := append(append([]recordingprofile.Profile{}, items[:index]...), items[index+1:]...)
	if err := u.storeRecordingProfiles(ctx, rctx, nextItems); err != nil {
		return false, err
	}
	u.recordVMSAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       auditActionRecordingProfileDeleted,
		ResourceType: "recording_profile",
		ResourceID:   current.ID,
		DetailsJSON: mustMarshalVMSAuditDetails(map[string]any{
			"profile_id":     current.ID,
			"name":           current.Name,
			"enabled":        current.Enabled,
			"status":         current.Status,
			"retention_days": current.RetentionDays,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return true, nil
}

func (u Usecase) ApplyRecordingProfileToCameraGroup(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	groupID uint64,
	profileID uint64,
) (CameraGroupRecordingScheduleBatchResult, error) {
	return u.applyRecordingProfileToCameraGroup(ctx, rctx, groupID, profileID, nil)
}

func (u Usecase) applyRecordingProfileToCameraGroup(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	groupID uint64,
	profileID uint64,
	group *cameragroupentity.CameraGroup,
) (CameraGroupRecordingScheduleBatchResult, error) {
	if groupID == 0 || profileID == 0 {
		return CameraGroupRecordingScheduleBatchResult{}, interfaces.ErrInvalidArgument
	}

	items, err := u.loadRecordingProfiles(ctx, rctx)
	if err != nil {
		return CameraGroupRecordingScheduleBatchResult{}, err
	}

	item, _, ok := recordingprofile.FindByID(items, profileID)
	if !ok {
		return CameraGroupRecordingScheduleBatchResult{}, interfaces.ErrNotFound
	}

	params := CameraGroupRecordingScheduleBatchParams{
		ScheduleName:  item.Name,
		ProfileID:     item.ID,
		RetentionDays: item.RetentionDays,
		Enabled:       item.Enabled,
		StartTime:     item.StartTime,
		EndTime:       item.EndTime,
		DaysOfWeek:    append([]uint32(nil), item.DaysOfWeek...),
		Status:        item.Status,
	}
	var result CameraGroupRecordingScheduleBatchResult
	if group != nil {
		if !isValidCameraGroupRecordingScheduleBatchParams(params) {
			return CameraGroupRecordingScheduleBatchResult{}, interfaces.ErrInvalidArgument
		}
		result, err = u.applyCameraGroupRecordingSchedule(ctx, rctx, *group, params)
	} else {
		result, err = u.ApplyCameraGroupRecordingSchedule(ctx, rctx, groupID, params)
	}
	if err != nil {
		return CameraGroupRecordingScheduleBatchResult{}, err
	}
	if result.Created+result.Updated > 0 {
		if u.RecordingPolicyBindings != nil {
			if _, err := u.RecordingPolicyBindings.UpsertRecordingPolicyBinding(ctx, rctx, bindingrepo.UpsertParams{
				ScopeKind:         bindingentity.ScopeCameraGroup,
				ScopeID:           groupID,
				RecordingPolicyID: item.ID,
				RetentionDays:     item.RetentionDays,
			}); err != nil {
				return CameraGroupRecordingScheduleBatchResult{}, err
			}
		}
	}
	return result, nil
}

func (u Usecase) ApplyRecordingProfileToCamera(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	cameraID uint64,
	profileID uint64,
) (RecordingProfileApplyCameraResult, error) {
	if u.Cameras == nil || u.RecordingSchedules == nil || u.RecordingPolicies == nil {
		return RecordingProfileApplyCameraResult{}, interfaces.ErrUnavailable
	}
	if cameraID == 0 || profileID == 0 {
		return RecordingProfileApplyCameraResult{}, interfaces.ErrInvalidArgument
	}

	items, err := u.loadRecordingProfiles(ctx, rctx)
	if err != nil {
		return RecordingProfileApplyCameraResult{}, err
	}

	item, _, ok := recordingprofile.FindByID(items, profileID)
	if !ok {
		return RecordingProfileApplyCameraResult{}, interfaces.ErrNotFound
	}

	camera, err := u.Cameras.GetCamera(ctx, rctx, cameraID)
	if err != nil {
		return RecordingProfileApplyCameraResult{}, err
	}

	list, _, err := u.RecordingSchedules.ListRecordingSchedules(ctx, rctx, recordingschedulerepo.ListFilter{
		CameraID: cameraID,
	}, pagination.Pagination{
		Page:    1,
		PerPage: 200,
		Sort:    "updated_at",
		Order:   "desc",
	})
	if err != nil {
		return RecordingProfileApplyCameraResult{}, err
	}
	matchingFallbackProfileID := uint64(0)
	matchingFallbackRetentionDays := uint32(0)
	if u.RecordingPolicyBindings != nil {
		cameraBindings, err := u.listRecordingPolicyBindingsByScope(ctx, rctx, bindingentity.ScopeCamera, []uint64{cameraID})
		if err != nil {
			return RecordingProfileApplyCameraResult{}, err
		}
		if cameraBinding := cameraBindings[cameraID]; cameraBinding != nil && cameraBinding.RecordingPolicyID == item.ID {
			matchingFallbackProfileID = cameraBinding.RecordingPolicyID
			matchingFallbackRetentionDays = firstNonZero(cameraBinding.RetentionDays, item.RetentionDays)
		}
	}
	matchingList, err := u.resolveRecordingSchedulesForMatching(ctx, rctx, list, matchingFallbackProfileID, matchingFallbackRetentionDays)
	if err != nil {
		return RecordingProfileApplyCameraResult{}, err
	}

	params := recordingschedulerepo.Params{
		DvrID:         camera.DvrID,
		CameraID:      camera.ID,
		UserID:        rctx.UserID,
		ScheduleName:  item.Name,
		ProfileID:     0,
		RetentionDays: scheduleRetentionDaysForWrite(item.ID, item.RetentionDays),
		Enabled:       item.Enabled,
		StartTime:     item.StartTime,
		EndTime:       item.EndTime,
		DaysOfWeek:    append([]uint32(nil), item.DaysOfWeek...),
		Status:        item.Status,
	}

	if existing, ok := findCameraScheduleForApply(matchingList, item.ID, item.Name); ok {
		updated, updateErr := u.RecordingSchedules.UpdateRecordingSchedule(ctx, rctx, existing.ID, params)
		if updateErr != nil {
			return RecordingProfileApplyCameraResult{}, updateErr
		}
		if u.RecordingPolicyBindings != nil {
			if _, err := u.RecordingPolicyBindings.UpsertRecordingPolicyBinding(ctx, rctx, bindingrepo.UpsertParams{
				ScopeKind:         bindingentity.ScopeCamera,
				ScopeID:           cameraID,
				RecordingPolicyID: item.ID,
				RetentionDays:     item.RetentionDays,
			}); err != nil {
				return RecordingProfileApplyCameraResult{}, err
			}
		}
		if err := u.syncRecordingScheduleBindingForWrite(ctx, rctx, updated.ID, item.ID, item.RetentionDays); err != nil {
			return RecordingProfileApplyCameraResult{}, err
		}
		resolved, err := u.resolveRecordingScheduleEffectivePolicies(ctx, rctx, []recordingscheduleentity.RecordingSchedule{updated})
		if err != nil {
			return RecordingProfileApplyCameraResult{}, err
		}
		u.recordVMSAudit(ctx, rctx, activitylogrepo.CreateInput{
			UserID:       rctx.UserID,
			Action:       auditActionRecordingProfileApplied,
			ResourceType: "camera",
			ResourceID:   cameraID,
			DetailsJSON: mustMarshalVMSAuditDetails(map[string]any{
				"camera_id":      cameraID,
				"profile_id":     item.ID,
				"profile_name":   item.Name,
				"schedule_id":    resolved[0].ID,
				"operation":      "updated",
				"retention_days": item.RetentionDays,
			}),
			IPAddress: rctx.IP,
			UserAgent: rctx.UserAgent,
		})
		return RecordingProfileApplyCameraResult{
			Operation: "updated",
			Schedule:  resolved[0],
		}, nil
	}

	created, createErr := u.RecordingSchedules.CreateRecordingSchedule(ctx, rctx, params)
	if createErr != nil {
		return RecordingProfileApplyCameraResult{}, createErr
	}
	if u.RecordingPolicyBindings != nil {
		if _, err := u.RecordingPolicyBindings.UpsertRecordingPolicyBinding(ctx, rctx, bindingrepo.UpsertParams{
			ScopeKind:         bindingentity.ScopeCamera,
			ScopeID:           cameraID,
			RecordingPolicyID: item.ID,
			RetentionDays:     item.RetentionDays,
		}); err != nil {
			return RecordingProfileApplyCameraResult{}, err
		}
	}
	if err := u.syncRecordingScheduleBindingForWrite(ctx, rctx, created.ID, item.ID, item.RetentionDays); err != nil {
		return RecordingProfileApplyCameraResult{}, err
	}
	resolved, err := u.resolveRecordingScheduleEffectivePolicies(ctx, rctx, []recordingscheduleentity.RecordingSchedule{created})
	if err != nil {
		return RecordingProfileApplyCameraResult{}, err
	}
	u.recordVMSAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       auditActionRecordingProfileApplied,
		ResourceType: "camera",
		ResourceID:   cameraID,
		DetailsJSON: mustMarshalVMSAuditDetails(map[string]any{
			"camera_id":      cameraID,
			"profile_id":     item.ID,
			"profile_name":   item.Name,
			"schedule_id":    resolved[0].ID,
			"operation":      "created",
			"retention_days": item.RetentionDays,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return RecordingProfileApplyCameraResult{
		Operation: "created",
		Schedule:  resolved[0],
	}, nil
}

func (u Usecase) loadRecordingProfiles(ctx context.Context, rctx requestcontext.RequestContext) ([]recordingprofile.Profile, error) {
	if u.RecordingPolicies == nil {
		return nil, interfaces.ErrUnavailable
	}
	value, err := u.RecordingPolicies.ListRecordingPolicies(ctx, rctx)
	if err != nil {
		return nil, err
	}
	return value, nil
}

func (u Usecase) storeRecordingProfiles(ctx context.Context, rctx requestcontext.RequestContext, items []recordingprofile.Profile) error {
	if u.RecordingPolicies == nil {
		return interfaces.ErrUnavailable
	}
	return u.RecordingPolicies.ReplaceRecordingPolicies(ctx, rctx, items)
}

func (u Usecase) now() time.Time {
	if u.Now != nil {
		return u.Now().UTC()
	}
	return time.Now().UTC()
}
