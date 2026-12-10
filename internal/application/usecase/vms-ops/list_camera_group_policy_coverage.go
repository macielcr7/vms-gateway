package vmsops

import (
	"context"
	"sort"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	bindingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy_binding"
)

func (u Usecase) ListCameraGroupPolicyCoverage(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	groupID uint64,
) ([]cameragroupentity.RecordingPolicyCoverageRow, error) {
	if groupID == 0 {
		return nil, interfaces.ErrInvalidArgument
	}
	if u.CameraGroups == nil || u.Cameras == nil || u.RecordingSchedules == nil {
		return nil, interfaces.ErrUnavailable
	}

	groups, err := u.CameraGroups.ListCameraGroups(ctx, rctx)
	if err != nil {
		return nil, err
	}

	group, ok := findCameraGroupByID(groups, groupID)
	if !ok {
		return nil, interfaces.ErrNotFound
	}

	profiles, err := u.loadRecordingProfiles(ctx, rctx)
	if err != nil {
		return nil, err
	}
	profilesByID := make(map[uint64]recordingprofile.Profile, len(profiles))
	for _, item := range profiles {
		profilesByID[item.ID] = item
	}

	cameras, err := u.Cameras.ListCamerasByDvr(ctx, rctx, group.DvrID)
	if err != nil {
		return nil, err
	}
	schedulesByCamera, err := u.listCameraGroupSchedules(ctx, rctx, []cameragroupentity.CameraGroup{group})
	if err != nil {
		return nil, err
	}
	cameraBindings, err := u.listRecordingPolicyBindingsByScope(ctx, rctx, bindingentity.ScopeCamera, group.CameraIDs)
	if err != nil {
		return nil, err
	}
	groupBindings, err := u.listCameraGroupPolicyBindings(ctx, rctx, []cameragroupentity.CameraGroup{group})
	if err != nil {
		return nil, err
	}

	return buildCameraGroupPolicyCoverageRows(group, cameras, profiles, profilesByID, schedulesByCamera, cameraBindings, groupBindings[group.ID]), nil
}

func (u Usecase) listRecordingPolicyBindingsByScope(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	scopeKind string,
	scopeIDs []uint64,
) (map[uint64]*bindingentity.Binding, error) {
	out := make(map[uint64]*bindingentity.Binding)
	if u.RecordingPolicyBindings == nil || len(scopeIDs) == 0 {
		return out, nil
	}

	items, err := u.RecordingPolicyBindings.ListRecordingPolicyBindings(ctx, rctx, bindingrepo.ListFilter{
		ScopeKind: scopeKind,
		ScopeIDs:  scopeIDs,
	})
	if err != nil {
		return nil, err
	}
	for index := range items {
		item := items[index]
		out[item.ScopeID] = &item
	}
	return out, nil
}

func findCameraGroupByID(items []cameragroupentity.CameraGroup, groupID uint64) (cameragroupentity.CameraGroup, bool) {
	for _, item := range items {
		if item.ID == groupID {
			return item, true
		}
	}
	return cameragroupentity.CameraGroup{}, false
}

func buildCameraGroupPolicyCoverageRows(
	group cameragroupentity.CameraGroup,
	cameras []cameraentity.Camera,
	profiles []recordingprofile.Profile,
	profilesByID map[uint64]recordingprofile.Profile,
	schedulesByCamera map[uint64][]recordingscheduleentity.RecordingSchedule,
	cameraBindings map[uint64]*bindingentity.Binding,
	groupBinding *bindingentity.Binding,
) []cameragroupentity.RecordingPolicyCoverageRow {
	selectedCameraIDs := make(map[uint64]struct{}, len(group.CameraIDs))
	for _, cameraID := range group.CameraIDs {
		selectedCameraIDs[cameraID] = struct{}{}
	}

	selectedCameras := make([]cameraentity.Camera, 0, len(group.CameraIDs))
	for _, item := range cameras {
		if _, ok := selectedCameraIDs[item.ID]; ok {
			selectedCameras = append(selectedCameras, item)
		}
	}
	sort.Slice(selectedCameras, func(i, j int) bool {
		if selectedCameras[i].Channel == selectedCameras[j].Channel {
			return selectedCameras[i].ID < selectedCameras[j].ID
		}
		return selectedCameras[i].Channel < selectedCameras[j].Channel
	})

	rows := make([]cameragroupentity.RecordingPolicyCoverageRow, 0, len(selectedCameras))
	for _, camera := range selectedCameras {
		row := cameragroupentity.RecordingPolicyCoverageRow{
			CameraID:     camera.ID,
			CameraName:   camera.Name,
			Channel:      camera.Channel,
			CameraStatus: string(camera.Status),
			PolicyKind:   "none",
			PolicySource: "none",
		}

		cameraSchedules := append([]recordingscheduleentity.RecordingSchedule(nil), schedulesByCamera[camera.ID]...)
		sort.Slice(cameraSchedules, func(i, j int) bool {
			return cameraSchedules[i].UpdatedAt.After(cameraSchedules[j].UpdatedAt)
		})

		if len(cameraSchedules) > 0 {
			primarySchedule := cameraSchedules[0]
			row.ScheduleName = primarySchedule.ScheduleName
			row.ScheduleCount = uint32(len(cameraSchedules))
			row.HasSchedule = true
			row.Enabled = primarySchedule.Enabled
			row.ScheduleStatus = primarySchedule.Status
			row.NextRunTime = primarySchedule.NextRunTime
		}

		effectiveBinding, bindingSource := resolveEffectivePolicyBinding(cameraBindings[camera.ID], groupBinding)
		if effectiveBinding != nil && effectiveBinding.RecordingPolicyID != 0 {
			profile, ok := profilesByID[effectiveBinding.RecordingPolicyID]
			row.PolicyKind = "profile_explicit"
			row.PolicySource = bindingSource
			row.ProfileID = effectiveBinding.RecordingPolicyID
			row.ProfileName = resolveProfileName(effectiveBinding.RecordingPolicyID, profile, ok)
			row.RetentionDays = firstNonZero(effectiveBinding.RetentionDays, profile.RetentionDays)
			rows = append(rows, row)
			continue
		}

		if len(cameraSchedules) == 0 {
			if effectiveBinding != nil {
				row.RetentionDays = effectiveBinding.RetentionDays
			}
			rows = append(rows, row)
			continue
		}

		primarySchedule := cameraSchedules[0]
		if primarySchedule.ProfileID != 0 {
			profile, ok := profilesByID[primarySchedule.ProfileID]
			row.PolicyKind = "profile_explicit"
			row.PolicySource = "schedule_profile"
			row.ProfileID = primarySchedule.ProfileID
			row.ProfileName = resolveProfileName(primarySchedule.ProfileID, profile, ok)
			row.RetentionDays = firstNonZero(primarySchedule.RetentionDays, profile.RetentionDays)
			rows = append(rows, row)
			continue
		}

		if inferredProfile, ok := findMatchingPolicyProfile(cameraSchedules, profiles); ok {
			row.PolicyKind = "profile_inferred"
			row.PolicySource = "schedule_match"
			row.ProfileID = inferredProfile.ID
			row.ProfileName = inferredProfile.Name
			row.RetentionDays = firstNonZero(primarySchedule.RetentionDays, bindingRetentionDays(effectiveBinding), inferredProfile.RetentionDays)
			rows = append(rows, row)
			continue
		}

		row.PolicyKind = "custom"
		row.PolicySource = "schedule_custom"
		row.RetentionDays = firstNonZero(primarySchedule.RetentionDays, bindingRetentionDays(effectiveBinding))
		rows = append(rows, row)
	}

	return rows
}

func resolveEffectivePolicyBinding(
	cameraBinding *bindingentity.Binding,
	groupBinding *bindingentity.Binding,
) (*bindingentity.Binding, string) {
	if cameraBinding != nil {
		return cameraBinding, "camera_binding"
	}
	if groupBinding != nil {
		return groupBinding, "group_binding"
	}
	return nil, "none"
}

func bindingRetentionDays(binding *bindingentity.Binding) uint32 {
	if binding == nil {
		return 0
	}
	return binding.RetentionDays
}

func findMatchingPolicyProfile(
	schedules []recordingscheduleentity.RecordingSchedule,
	profiles []recordingprofile.Profile,
) (recordingprofile.Profile, bool) {
	for index := range profiles {
		profile := profiles[index]
		for _, schedule := range schedules {
			if scheduleMatchesProfile(schedule, profile) {
				return profile, true
			}
		}
	}
	return recordingprofile.Profile{}, false
}
