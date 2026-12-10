package recordingprofiles

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1VmsRecordingProfiles(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_profiles.list", "recording_schedules.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		items, err := h.ctx.Deps.VmsUC.ListRecordingProfiles(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.RecordingProfile, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPI(item))
		}
		return http.StatusOK, openapi.RecordingProfileListResponse{Items: out}, nil
	})
}

func (h Handler) PostV1VmsRecordingProfiles(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_profiles.create", "recording_schedules.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.recording_profiles.create", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req openapi.RecordingProfileUpsertRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			params, httpErr := validateUpsertRequest(req)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.VmsUC.CreateRecordingProfile(r.Context(), middleware.RequestContext(r), params)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusCreated, openapi.RecordingProfileResponse{Data: toOpenAPI(item)}, nil
		}),
	)
}

func (h Handler) PatchV1VmsRecordingProfilesProfileId(c *gin.Context, profileId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_profiles.update", "recording_schedules.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ProfileID int64 `json:"profile_id" valid:"required~must be greater than 0,positive"`
		}{ProfileID: profileId}); httpErr != nil {
			return 0, nil, httpErr
		}

		var req openapi.RecordingProfileUpsertRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		params, httpErr := validateUpsertRequest(req)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		item, err := h.ctx.Deps.VmsUC.UpdateRecordingProfile(r.Context(), middleware.RequestContext(r), uint64(profileId), params)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.RecordingProfileResponse{Data: toOpenAPI(item)}, nil
	})
}

func (h Handler) DeleteV1VmsRecordingProfilesProfileId(c *gin.Context, profileId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_profiles.delete", "recording_schedules.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ProfileID int64 `json:"profile_id" valid:"required~must be greater than 0,positive"`
		}{ProfileID: profileId}); httpErr != nil {
			return 0, nil, httpErr
		}

		deleted, err := h.ctx.Deps.VmsUC.DeleteRecordingProfile(r.Context(), middleware.RequestContext(r), uint64(profileId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		if !deleted {
			return 0, nil, &middleware.HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
		}
		return http.StatusNoContent, nil, nil
	})
}

func (h Handler) PostV1VmsRecordingProfilesProfileIdApplyCamera(c *gin.Context, profileId int64) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		var req openapi.RecordingProfileApplyCameraRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		return shared.CheckReplayResource(r, uint64(req.CameraId), h.ctx.Deps.CatalogUC.GetCamera)
	}}
	h.ctx.ServeAuthJSON(c, "gateway.recording_profiles.apply_camera", "recording_schedules.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.recording_profiles.apply_camera", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ProfileID int64 `json:"profile_id" valid:"required~must be greater than 0,positive"`
			}{ProfileID: profileId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.RecordingProfileApplyCameraRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(struct {
				CameraID int64 `json:"camera_id" valid:"required~must be greater than 0,positive"`
			}{CameraID: req.CameraId}); httpErr != nil {
				return 0, nil, httpErr
			}

			result, err := h.ctx.Deps.VmsUC.ApplyRecordingProfileToCamera(r.Context(), middleware.RequestContext(r), uint64(req.CameraId), uint64(profileId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.RecordingProfileApplyCameraResponse{
				Data:      toOpenAPIRecordingSchedule(result.Schedule),
				Operation: openapi.RecordingProfileApplyCameraResponseOperation(result.Operation),
			}, nil
		}),
	)
}

func validateUpsertRequest(req openapi.RecordingProfileUpsertRequest) (recordingprofile.Params, *middleware.HTTPError) {
	params := recordingprofile.Params{
		Name:          strings.TrimSpace(req.Name),
		Description:   strings.TrimSpace(stringValue(req.Description)),
		Enabled:       req.Enabled,
		Status:        strings.ToLower(strings.TrimSpace(string(req.Status))),
		RetentionDays: uint32Value(req.RetentionDays),
		StartTime:     normalizeClock(req.StartTime),
		EndTime:       normalizeClock(req.EndTime),
		DaysOfWeek:    toUint32Slice(req.DaysOfWeek),
	}

	if httpErr := shared.ValidateStruct(struct {
		Name   string `json:"name" valid:"required,stringlength(1|100)"`
		Status string `json:"status" valid:"required,in(active|inactive)"`
	}{Name: params.Name, Status: params.Status}); httpErr != nil {
		return recordingprofile.Params{}, httpErr
	}
	if len(params.Description) > 255 {
		return recordingprofile.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "description is invalid"}
	}
	if err := validateClock(params.StartTime); err != nil {
		return recordingprofile.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: err.Error()}
	}
	if err := validateClock(params.EndTime); err != nil {
		return recordingprofile.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: err.Error()}
	}
	if params.RetentionDays > 3650 {
		return recordingprofile.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "retention_days must be between 1 and 3650"}
	}
	if len(params.DaysOfWeek) == 0 {
		return recordingprofile.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "days_of_week is required"}
	}
	for _, day := range params.DaysOfWeek {
		if day < 1 || day > 7 {
			return recordingprofile.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "days_of_week must contain values between 1 and 7"}
		}
	}
	return params, nil
}

func toOpenAPI(item recordingprofile.Profile) openapi.RecordingProfile {
	return openapi.RecordingProfile{
		Id:            int64(item.ID),
		Name:          item.Name,
		Description:   optionalString(item.Description),
		Enabled:       item.Enabled,
		Status:        openapi.RecordingProfileStatus(item.Status),
		RetentionDays: optionalInt(item.RetentionDays),
		StartTime:     item.StartTime,
		EndTime:       item.EndTime,
		DaysOfWeek:    toIntSlice(item.DaysOfWeek),
		CreatedBy:     int64(item.CreatedBy),
		UpdatedBy:     int64(item.UpdatedBy),
		CreatedAt:     item.CreatedAt,
		UpdatedAt:     item.UpdatedAt,
	}
}

func toOpenAPIRecordingSchedule(item recordingscheduleentity.RecordingSchedule) openapi.RecordingSchedule {
	out := openapi.RecordingSchedule{
		Id:           int64(item.ID),
		DvrId:        int64(item.DvrID),
		CameraId:     int64(item.CameraID),
		UserId:       int64(item.UserID),
		ScheduleName: item.ScheduleName,
		Enabled:      item.Enabled,
		StartTime:    item.StartTime,
		EndTime:      item.EndTime,
		DaysOfWeek:   toIntSlice(item.DaysOfWeek),
		Status:       openapi.RecordingScheduleStatus(item.Status),
		CreatedAt:    item.CreatedAt,
		UpdatedAt:    item.UpdatedAt,
	}
	if item.ProfileID != 0 {
		profileID := int64(item.ProfileID)
		out.ProfileId = &profileID
	}
	if item.RetentionDays != 0 {
		retentionDays := int(item.RetentionDays)
		out.RetentionDays = &retentionDays
	}
	if !item.LastRunTime.IsZero() {
		out.LastRunTime = &item.LastRunTime
	}
	if !item.NextRunTime.IsZero() {
		out.NextRunTime = &item.NextRunTime
	}
	return out
}

func optionalString(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func optionalInt(value uint32) *int {
	if value == 0 {
		return nil
	}
	result := int(value)
	return &result
}

func normalizeClock(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) == len("15:04") {
		return trimmed + ":00"
	}
	return trimmed
}

func validateClock(value string) error {
	if _, err := time.Parse("15:04:05", value); err != nil {
		return err
	}
	return nil
}

func toUint32Slice(items []int) []uint32 {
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

func toIntSlice(items []uint32) []int {
	out := make([]int, 0, len(items))
	for _, item := range items {
		out = append(out, int(item))
	}
	return out
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func uint32Value(value *int) uint32 {
	if value == nil || *value <= 0 {
		return 0
	}
	return uint32(*value)
}
