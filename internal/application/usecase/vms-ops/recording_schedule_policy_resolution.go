package vmsops

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	bindingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy_binding"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func (u Usecase) syncRecordingScheduleCameraBindingForWrite(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	cameraID uint64,
	profileID uint64,
	retentionDays uint32,
) error {
	if cameraID == 0 || u.RecordingPolicyBindings == nil {
		return nil
	}

	if profileID == 0 {
		_, err := u.RecordingPolicyBindings.DeleteRecordingPolicyBinding(ctx, rctx, bindingentity.ScopeCamera, cameraID)
		return err
	}

	_, err := u.RecordingPolicyBindings.UpsertRecordingPolicyBinding(ctx, rctx, bindingrepo.UpsertParams{
		ScopeKind:         bindingentity.ScopeCamera,
		ScopeID:           cameraID,
		RecordingPolicyID: profileID,
		RetentionDays:     retentionDays,
	})
	return err
}

func (u Usecase) syncRecordingScheduleBindingForWrite(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	scheduleID uint64,
	profileID uint64,
	retentionDays uint32,
) error {
	if scheduleID == 0 || u.RecordingPolicyBindings == nil {
		return nil
	}

	if profileID == 0 && retentionDays == 0 {
		_, err := u.RecordingPolicyBindings.DeleteRecordingPolicyBinding(ctx, rctx, bindingentity.ScopeSchedule, scheduleID)
		return err
	}
	if profileID != 0 {
		_, err := u.RecordingPolicyBindings.DeleteRecordingPolicyBinding(ctx, rctx, bindingentity.ScopeSchedule, scheduleID)
		return err
	}

	_, err := u.RecordingPolicyBindings.UpsertRecordingPolicyBinding(ctx, rctx, bindingrepo.UpsertParams{
		ScopeKind:         bindingentity.ScopeSchedule,
		ScopeID:           scheduleID,
		RecordingPolicyID: 0,
		RetentionDays:     retentionDays,
	})
	return err
}

func (u Usecase) reconcileRecordingScheduleCameraBinding(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	cameraID uint64,
) error {
	if cameraID == 0 || u.RecordingSchedules == nil || u.RecordingPolicyBindings == nil {
		return nil
	}

	items, _, err := u.RecordingSchedules.ListRecordingSchedules(ctx, rctx, recordingschedulerepo.ListFilter{
		CameraID: cameraID,
	}, pagination.Pagination{
		Page:    1,
		PerPage: 200,
		Sort:    "updated_at",
		Order:   "desc",
	})
	if err != nil {
		return err
	}

	if len(items) == 0 {
		_, err := u.RecordingPolicyBindings.DeleteRecordingPolicyBinding(ctx, rctx, bindingentity.ScopeCamera, cameraID)
		return err
	}

	currentBindings, err := u.listRecordingPolicyBindingsByScope(ctx, rctx, bindingentity.ScopeCamera, []uint64{cameraID})
	if err != nil {
		return err
	}
	var selected *recordingscheduleentity.RecordingSchedule
	for index := range items {
		if items[index].ProfileID != 0 {
			selected = &items[index]
			break
		}
	}
	if current := currentBindings[cameraID]; current != nil && current.RecordingPolicyID != 0 {
		if selected == nil {
			return nil
		}
		if selected.ProfileID == current.RecordingPolicyID {
			return nil
		}
	}
	if selected == nil {
		return nil
	}

	retentionDays := selected.RetentionDays
	if retentionDays == 0 && u.RecordingPolicies != nil {
		profiles, err := u.loadRecordingProfiles(ctx, rctx)
		if err != nil {
			return err
		}
		for _, profile := range profiles {
			if profile.ID == selected.ProfileID {
				retentionDays = profile.RetentionDays
				break
			}
		}
	}

	_, err = u.RecordingPolicyBindings.UpsertRecordingPolicyBinding(ctx, rctx, bindingrepo.UpsertParams{
		ScopeKind:         bindingentity.ScopeCamera,
		ScopeID:           cameraID,
		RecordingPolicyID: selected.ProfileID,
		RetentionDays:     retentionDays,
	})
	return err
}

func (u Usecase) resolveRecordingSchedulesForMatching(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	items []recordingscheduleentity.RecordingSchedule,
	fallbackProfileID uint64,
	fallbackRetentionDays uint32,
) ([]recordingscheduleentity.RecordingSchedule, error) {
	out, err := u.resolveRecordingScheduleEffectivePolicies(ctx, rctx, items)
	if err != nil {
		return nil, err
	}
	if fallbackProfileID == 0 {
		return out, nil
	}
	for index := range out {
		if out[index].ProfileID != 0 {
			continue
		}
		out[index].ProfileID = fallbackProfileID
		out[index].RetentionDays = firstNonZero(out[index].RetentionDays, fallbackRetentionDays)
	}
	return out, nil
}

func (u Usecase) resolveRecordingScheduleGroupBindings(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	items []recordingscheduleentity.RecordingSchedule,
) (map[uint64]*bindingentity.Binding, error) {
	out := make(map[uint64]*bindingentity.Binding)
	if u.CameraGroups == nil || u.RecordingPolicyBindings == nil || len(items) == 0 {
		return out, nil
	}

	groups, err := u.CameraGroups.ListCameraGroups(ctx, rctx)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return out, nil
	}

	groupBindings, err := u.listCameraGroupPolicyBindings(ctx, rctx, groups)
	if err != nil {
		return nil, err
	}
	if len(groupBindings) == 0 {
		return out, nil
	}

	type scheduleKey struct {
		dvrID    uint64
		cameraID uint64
	}
	relevantKeys := make(map[scheduleKey]struct{}, len(items))
	for _, item := range items {
		if item.DvrID == 0 || item.CameraID == 0 {
			continue
		}
		relevantKeys[scheduleKey{dvrID: item.DvrID, cameraID: item.CameraID}] = struct{}{}
	}

	for _, group := range groups {
		binding := groupBindings[group.ID]
		if binding == nil {
			continue
		}
		for _, cameraID := range group.CameraIDs {
			key := scheduleKey{dvrID: group.DvrID, cameraID: cameraID}
			if _, ok := relevantKeys[key]; !ok {
				continue
			}

			current := out[cameraID]
			if current == nil || binding.UpdatedAt.After(current.UpdatedAt) || (binding.UpdatedAt.Equal(current.UpdatedAt) && binding.ID > current.ID) {
				out[cameraID] = binding
			}
		}
	}

	return out, nil
}

func (u Usecase) resolveRecordingScheduleEffectivePolicies(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	items []recordingscheduleentity.RecordingSchedule,
) ([]recordingscheduleentity.RecordingSchedule, error) {
	if len(items) == 0 {
		return items, nil
	}

	profilesByID := make(map[uint64]recordingprofile.Profile)
	if u.RecordingPolicies != nil {
		profiles, err := u.loadRecordingProfiles(ctx, rctx)
		if err != nil {
			return nil, err
		}
		for _, item := range profiles {
			profilesByID[item.ID] = item
		}
	}

	cameraBindings := make(map[uint64]*bindingentity.Binding)
	scheduleBindings := make(map[uint64]*bindingentity.Binding)
	groupBindings := make(map[uint64]*bindingentity.Binding)
	if u.RecordingPolicyBindings != nil {
		cameraIDs := make([]uint64, 0, len(items))
		scheduleIDs := make([]uint64, 0, len(items))
		seen := make(map[uint64]struct{}, len(items))
		seenSchedule := make(map[uint64]struct{}, len(items))
		for _, item := range items {
			if item.CameraID == 0 {
			} else if _, ok := seen[item.CameraID]; !ok {
				seen[item.CameraID] = struct{}{}
				cameraIDs = append(cameraIDs, item.CameraID)
			}
			if item.ID == 0 {
				continue
			}
			if _, ok := seenSchedule[item.ID]; ok {
				continue
			}
			seenSchedule[item.ID] = struct{}{}
			scheduleIDs = append(scheduleIDs, item.ID)
		}

		bindings, err := u.listRecordingPolicyBindingsByScope(ctx, rctx, bindingentity.ScopeCamera, cameraIDs)
		if err != nil {
			return nil, err
		}
		cameraBindings = bindings

		scheduleBindings, err = u.listRecordingPolicyBindingsByScope(ctx, rctx, bindingentity.ScopeSchedule, scheduleIDs)
		if err != nil {
			return nil, err
		}

		groupBindings, err = u.resolveRecordingScheduleGroupBindings(ctx, rctx, items)
		if err != nil {
			return nil, err
		}
	}

	out := append([]recordingscheduleentity.RecordingSchedule(nil), items...)
	for index := range out {
		item := out[index]
		if binding := scheduleBindings[item.ID]; binding != nil {
			item.ProfileID = binding.RecordingPolicyID
			if binding.RecordingPolicyID != 0 {
				if profile, ok := profilesByID[item.ProfileID]; ok {
					item.RetentionDays = firstNonZero(binding.RetentionDays, profile.RetentionDays)
				} else {
					item.RetentionDays = binding.RetentionDays
				}
			} else {
				item.RetentionDays = binding.RetentionDays
			}
			out[index] = item
			continue
		}
		if binding := cameraBindings[item.CameraID]; binding != nil && binding.RecordingPolicyID != 0 {
			item.ProfileID = binding.RecordingPolicyID
			if profile, ok := profilesByID[item.ProfileID]; ok {
				item.RetentionDays = firstNonZero(binding.RetentionDays, profile.RetentionDays, item.RetentionDays)
			} else {
				item.RetentionDays = firstNonZero(binding.RetentionDays, item.RetentionDays)
			}
			out[index] = item
			continue
		}

		if binding := groupBindings[item.CameraID]; binding != nil && binding.RecordingPolicyID != 0 {
			item.ProfileID = binding.RecordingPolicyID
			if profile, ok := profilesByID[item.ProfileID]; ok {
				item.RetentionDays = firstNonZero(binding.RetentionDays, profile.RetentionDays, item.RetentionDays)
			} else {
				item.RetentionDays = firstNonZero(binding.RetentionDays, item.RetentionDays)
			}
			out[index] = item
			continue
		}

		if item.ProfileID != 0 {
			if profile, ok := profilesByID[item.ProfileID]; ok {
				item.RetentionDays = firstNonZero(item.RetentionDays, profile.RetentionDays)
				out[index] = item
			}
		}
	}

	return out, nil
}
