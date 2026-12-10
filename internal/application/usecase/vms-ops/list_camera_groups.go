package vmsops

import (
	"context"
	"fmt"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	bindingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy_binding"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

const cameraGroupSchedulesPerPage uint32 = 200

func (u Usecase) ListCameraGroups(ctx context.Context, rctx requestcontext.RequestContext) ([]cameragroupentity.CameraGroup, error) {
	if u.CameraGroups == nil {
		return nil, interfaces.ErrUnavailable
	}

	items, err := u.CameraGroups.ListCameraGroups(ctx, rctx)
	if err != nil || len(items) == 0 {
		return items, err
	}

	if u.RecordingSchedules == nil {
		return items, nil
	}

	profiles := []recordingprofile.Profile{}
	if u.RecordingPolicies != nil {
		profiles, err = u.loadRecordingProfiles(ctx, rctx)
		if err != nil {
			return nil, err
		}
	}

	schedulesByCamera, err := u.listCameraGroupSchedules(ctx, rctx, items)
	if err != nil {
		return nil, err
	}
	groupBindings, err := u.listCameraGroupPolicyBindings(ctx, rctx, items)
	if err != nil {
		return nil, err
	}

	profilesByID := make(map[uint64]recordingprofile.Profile, len(profiles))
	for _, item := range profiles {
		profilesByID[item.ID] = item
	}

	for index := range items {
		summary := buildCameraGroupRecordingPolicySummary(items[index], groupBindings[items[index].ID], profiles, profilesByID, schedulesByCamera)
		items[index].RecordingPolicySummary = &summary
		items[index].RecordingProfileID = 0
		items[index].RecordingRetentionDays = 0
	}

	return items, nil
}

func (u Usecase) listCameraGroupPolicyBindings(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	groups []cameragroupentity.CameraGroup,
) (map[uint64]*bindingentity.Binding, error) {
	out := make(map[uint64]*bindingentity.Binding)
	if u.RecordingPolicyBindings == nil {
		return out, nil
	}

	scopeIDs := make([]uint64, 0, len(groups))
	for _, group := range groups {
		if group.ID != 0 {
			scopeIDs = append(scopeIDs, group.ID)
		}
	}
	if len(scopeIDs) == 0 {
		return out, nil
	}

	items, err := u.RecordingPolicyBindings.ListRecordingPolicyBindings(ctx, rctx, bindingrepo.ListFilter{
		ScopeKind: bindingentity.ScopeCameraGroup,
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

func (u Usecase) listCameraGroupSchedules(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	groups []cameragroupentity.CameraGroup,
) (map[uint64][]recordingscheduleentity.RecordingSchedule, error) {
	cameraIDs := uniqueCameraIDs(groups)
	out := make(map[uint64][]recordingscheduleentity.RecordingSchedule, len(cameraIDs))

	for _, cameraID := range cameraIDs {
		var (
			page uint32 = 1
			all  []recordingscheduleentity.RecordingSchedule
		)

		for {
			items, meta, err := u.RecordingSchedules.ListRecordingSchedules(ctx, rctx, recordingschedulerepo.ListFilter{
				CameraID: cameraID,
			}, pagination.Pagination{
				Page:    page,
				PerPage: cameraGroupSchedulesPerPage,
				Sort:    "updated_at",
				Order:   "desc",
			})
			if err != nil {
				return nil, err
			}

			all = append(all, items...)
			if len(items) == 0 || meta.PerPage == 0 || uint64(len(all)) >= meta.Total {
				break
			}
			page++
		}

		out[cameraID] = all
	}

	return out, nil
}

func uniqueCameraIDs(groups []cameragroupentity.CameraGroup) []uint64 {
	seen := make(map[uint64]struct{})
	out := make([]uint64, 0)

	for _, group := range groups {
		for _, cameraID := range group.CameraIDs {
			if cameraID == 0 {
				continue
			}
			if _, ok := seen[cameraID]; ok {
				continue
			}
			seen[cameraID] = struct{}{}
			out = append(out, cameraID)
		}
	}

	return out
}

func buildCameraGroupRecordingPolicySummary(
	group cameragroupentity.CameraGroup,
	binding *bindingentity.Binding,
	profiles []recordingprofile.Profile,
	profilesByID map[uint64]recordingprofile.Profile,
	schedulesByCamera map[uint64][]recordingscheduleentity.RecordingSchedule,
) cameragroupentity.RecordingPolicySummary {
	totalCameras := uint32(len(group.CameraIDs))
	if totalCameras == 0 {
		return cameragroupentity.RecordingPolicySummary{
			Kind:           "none",
			MatchedCameras: 0,
			TotalCameras:   0,
		}
	}

	groupSchedules := make([]recordingscheduleentity.RecordingSchedule, 0)
	for _, cameraID := range group.CameraIDs {
		groupSchedules = append(groupSchedules, schedulesByCamera[cameraID]...)
	}

	bindingProfileID := uint64(0)
	bindingRetentionDays := uint32(0)
	hasBinding := binding != nil
	if hasBinding {
		bindingProfileID = binding.RecordingPolicyID
		bindingRetentionDays = binding.RetentionDays
	}

	if bindingProfileID != 0 {
		profile, ok := profilesByID[bindingProfileID]
		matchedCameras := countMatchedCameras(group.CameraIDs, schedulesByCamera, func(schedule recordingscheduleentity.RecordingSchedule) bool {
			if schedule.ProfileID == bindingProfileID {
				return true
			}
			return ok && schedule.ProfileID == 0 && scheduleMatchesProfile(schedule, profile)
		})

		return cameragroupentity.RecordingPolicySummary{
			Kind:           matchedKind(totalCameras, matchedCameras),
			ProfileID:      bindingProfileID,
			ProfileName:    resolveProfileName(bindingProfileID, profile, ok),
			MatchedCameras: matchedCameras,
			TotalCameras:   totalCameras,
			RetentionDays:  firstNonZero(bindingRetentionDays, profile.RetentionDays),
		}
	}

	if hasBinding && bindingProfileID == 0 {
		coveredCameras := countCoveredCameras(groupSchedules)
		if coveredCameras > 0 {
			return cameragroupentity.RecordingPolicySummary{
				Kind:           "custom",
				MatchedCameras: coveredCameras,
				TotalCameras:   totalCameras,
				ScheduleName:   resolveCommonScheduleName(group.CameraIDs, schedulesByCamera),
				RetentionDays:  bindingRetentionDays,
			}
		}
	}

	bestProfile, bestMatchedCameras := findBestMatchingProfile(group.CameraIDs, profiles, schedulesByCamera)
	if bestProfile != nil && bestMatchedCameras == totalCameras {
		return cameragroupentity.RecordingPolicySummary{
			Kind:           "profile_full",
			ProfileID:      bestProfile.ID,
			ProfileName:    bestProfile.Name,
			MatchedCameras: bestMatchedCameras,
			TotalCameras:   totalCameras,
			RetentionDays:  bestProfile.RetentionDays,
		}
	}

	if bestProfile != nil && bestMatchedCameras > 0 {
		return cameragroupentity.RecordingPolicySummary{
			Kind:           "profile_partial",
			ProfileID:      bestProfile.ID,
			ProfileName:    bestProfile.Name,
			MatchedCameras: bestMatchedCameras,
			TotalCameras:   totalCameras,
			RetentionDays:  bestProfile.RetentionDays,
		}
	}

	if hasExplicitScheduleProfiles(groupSchedules) {
		return cameragroupentity.RecordingPolicySummary{
			Kind:           "custom",
			MatchedCameras: countCoveredCameras(groupSchedules),
			TotalCameras:   totalCameras,
			ScheduleName:   resolveCommonScheduleName(group.CameraIDs, schedulesByCamera),
			RetentionDays:  bindingRetentionDays,
		}
	}

	coveredCameras := countCoveredCameras(groupSchedules)
	if coveredCameras > 0 {
		return cameragroupentity.RecordingPolicySummary{
			Kind:           "custom",
			MatchedCameras: coveredCameras,
			TotalCameras:   totalCameras,
			ScheduleName:   resolveCommonScheduleName(group.CameraIDs, schedulesByCamera),
			RetentionDays:  bindingRetentionDays,
		}
	}

	return cameragroupentity.RecordingPolicySummary{
		Kind:           "none",
		MatchedCameras: 0,
		TotalCameras:   totalCameras,
	}
}

func findBestMatchingProfile(
	cameraIDs []uint64,
	profiles []recordingprofile.Profile,
	schedulesByCamera map[uint64][]recordingscheduleentity.RecordingSchedule,
) (*recordingprofile.Profile, uint32) {
	var (
		bestProfile        *recordingprofile.Profile
		bestMatchedCameras uint32
	)

	for index := range profiles {
		profile := &profiles[index]
		matchedCameras := countMatchedCameras(cameraIDs, schedulesByCamera, func(schedule recordingscheduleentity.RecordingSchedule) bool {
			return scheduleMatchesProfile(schedule, *profile)
		})
		if matchedCameras > bestMatchedCameras {
			bestProfile = profile
			bestMatchedCameras = matchedCameras
		}
	}

	return bestProfile, bestMatchedCameras
}

func countMatchedCameras(
	cameraIDs []uint64,
	schedulesByCamera map[uint64][]recordingscheduleentity.RecordingSchedule,
	matches func(schedule recordingscheduleentity.RecordingSchedule) bool,
) uint32 {
	var matched uint32
	for _, cameraID := range cameraIDs {
		for _, schedule := range schedulesByCamera[cameraID] {
			if matches(schedule) {
				matched++
				break
			}
		}
	}
	return matched
}

func countCoveredCameras(schedules []recordingscheduleentity.RecordingSchedule) uint32 {
	seen := make(map[uint64]struct{})
	for _, item := range schedules {
		if item.CameraID == 0 {
			continue
		}
		seen[item.CameraID] = struct{}{}
	}
	return uint32(len(seen))
}

func hasExplicitScheduleProfiles(items []recordingscheduleentity.RecordingSchedule) bool {
	for _, item := range items {
		if item.ProfileID != 0 {
			return true
		}
	}
	return false
}

func matchedKind(totalCameras, matchedCameras uint32) string {
	if totalCameras > 0 && matchedCameras == totalCameras {
		return "profile_full"
	}
	return "profile_partial"
}

func resolveProfileName(profileID uint64, profile recordingprofile.Profile, ok bool) string {
	if ok && strings.TrimSpace(profile.Name) != "" {
		return profile.Name
	}
	return fmt.Sprintf("Perfil #%d", profileID)
}

func scheduleMatchesProfile(schedule recordingscheduleentity.RecordingSchedule, profile recordingprofile.Profile) bool {
	return schedule.ScheduleName == profile.Name &&
		schedule.Enabled == profile.Enabled &&
		schedule.Status == profile.Status &&
		schedule.StartTime == profile.StartTime &&
		schedule.EndTime == profile.EndTime &&
		sameDaysOfWeek(schedule.DaysOfWeek, profile.DaysOfWeek)
}

func sameDaysOfWeek(left []uint32, right []uint32) bool {
	if len(left) != len(right) {
		return false
	}

	leftMap := make(map[uint32]struct{}, len(left))
	for _, item := range left {
		leftMap[item] = struct{}{}
	}

	for _, item := range right {
		if _, ok := leftMap[item]; !ok {
			return false
		}
	}

	return true
}

func resolveCommonScheduleName(cameraIDs []uint64, schedulesByCamera map[uint64][]recordingscheduleentity.RecordingSchedule) string {
	var commonName string
	for index, cameraID := range cameraIDs {
		items := schedulesByCamera[cameraID]
		if len(items) == 0 {
			return ""
		}
		if index == 0 {
			commonName = items[0].ScheduleName
			continue
		}
		if commonName != items[0].ScheduleName {
			return ""
		}
	}
	return commonName
}

func firstNonZero(values ...uint32) uint32 {
	for _, item := range values {
		if item != 0 {
			return item
		}
	}
	return 0
}
