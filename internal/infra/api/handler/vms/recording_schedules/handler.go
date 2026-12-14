package recordingschedules

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1VmsRecordingSchedules(c *gin.Context, params openapi.GetV1VmsRecordingSchedulesParams) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_schedules.list", "recording_schedules.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, stringEnumPtr(params.Sort), stringEnumPtr(params.Order), params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		if httpErr := vmsshared.ValidateMediaWindowQuery(r.URL.Query()); httpErr != nil {
			return 0, nil, httpErr
		}
		var enabled *bool
		if params.Enabled != nil {
			value := bool(*params.Enabled)
			enabled = &value
		}

		items, meta, err := h.ctx.Deps.VmsUC.ListRecordingSchedules(r.Context(), middleware.RequestContext(r), recordingschedulerepo.ListFilter{
			DvrID:    uint64Value(params.DvrId),
			CameraID: uint64Value(params.CameraId),
			From:     params.From,
			To:       params.To,
			Status:   stringEnumValue(params.Status),
			Enabled:  enabled,
			Query:    stringValue(params.Q),
		}, p)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		canReadRecordings := params.From != nil && len(items) > 0 && h.ctx.HasOptionalPermission(r, "recordings.read")
		out := make([]openapi.RecordingSchedule, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIListItem(item, canReadRecordings))
		}
		return http.StatusOK, openapi.RecordingScheduleListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1VmsRecordingSchedules(c *gin.Context) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		var req openapi.RecordingScheduleUpsertRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		return middleware.MapError(h.ctx.Deps.VmsUC.EnsureDvrCameraAccess(r.Context(), middleware.RequestContext(r), uint64(req.DvrId), []uint64{uint64(req.CameraId)}))
	}}
	h.ctx.ServeAuthJSON(c, "gateway.recording_schedules.create", "recording_schedules.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.recording_schedules.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req openapi.RecordingScheduleUpsertRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			params, httpErr := validateUpsertRequest(req)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.VmsUC.CreateRecordingSchedule(r.Context(), middleware.RequestContext(r), params)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusCreated, openapi.RecordingScheduleResponse{Data: toOpenAPI(item)}, nil
		}),
	)
}

func (h Handler) PatchV1VmsRecordingSchedulesScheduleId(c *gin.Context, scheduleId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_schedules.update", "recording_schedules.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ScheduleID int64 `json:"schedule_id" valid:"required~must be greater than 0,positive"`
		}{ScheduleID: scheduleId}); httpErr != nil {
			return 0, nil, httpErr
		}

		var req openapi.RecordingScheduleUpsertRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		params, httpErr := validateUpsertRequest(req)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		item, err := h.ctx.Deps.VmsUC.UpdateRecordingSchedule(r.Context(), middleware.RequestContext(r), uint64(scheduleId), params)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.RecordingScheduleResponse{Data: toOpenAPI(item)}, nil
	})
}

func (h Handler) DeleteV1VmsRecordingSchedulesScheduleId(c *gin.Context, scheduleId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_schedules.delete", "recording_schedules.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ScheduleID int64 `json:"schedule_id" valid:"required~must be greater than 0,positive"`
		}{ScheduleID: scheduleId}); httpErr != nil {
			return 0, nil, httpErr
		}

		deleted, err := h.ctx.Deps.VmsUC.DeleteRecordingSchedule(r.Context(), middleware.RequestContext(r), uint64(scheduleId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		if !deleted {
			return 0, nil, &middleware.HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
		}
		return http.StatusNoContent, nil, nil
	})
}

func validateUpsertRequest(req openapi.RecordingScheduleUpsertRequest) (recordingschedulerepo.Params, *middleware.HTTPError) {
	params := recordingschedulerepo.Params{
		DvrID:         uint64(req.DvrId),
		CameraID:      uint64(req.CameraId),
		ScheduleName:  strings.TrimSpace(req.ScheduleName),
		ProfileID:     uint64Value(req.ProfileId),
		RetentionDays: uint32Value(req.RetentionDays),
		Enabled:       req.Enabled,
		StartTime:     normalizeClock(req.StartTime),
		EndTime:       normalizeClock(req.EndTime),
		DaysOfWeek:    toUint32Slice(req.DaysOfWeek),
		Status:        strings.ToLower(strings.TrimSpace(string(req.Status))),
	}

	if httpErr := shared.ValidateStruct(struct {
		DvrID        int64  `json:"dvr_id" valid:"required~must be greater than 0,positive"`
		CameraID     int64  `json:"camera_id" valid:"required~must be greater than 0,positive"`
		ScheduleName string `json:"schedule_name" valid:"required,stringlength(1|100)"`
		Status       string `json:"status" valid:"required,in(active|inactive)"`
	}{DvrID: req.DvrId, CameraID: req.CameraId, ScheduleName: params.ScheduleName, Status: params.Status}); httpErr != nil {
		return recordingschedulerepo.Params{}, httpErr
	}
	if err := validateClock(params.StartTime); err != nil {
		return recordingschedulerepo.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: err.Error()}
	}
	if err := validateClock(params.EndTime); err != nil {
		return recordingschedulerepo.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: err.Error()}
	}
	if params.RetentionDays > 3650 {
		return recordingschedulerepo.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "retention_days must be between 1 and 3650"}
	}
	if len(params.DaysOfWeek) == 0 {
		return recordingschedulerepo.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "days_of_week is required"}
	}
	for _, day := range params.DaysOfWeek {
		if day < 1 || day > 7 {
			return recordingschedulerepo.Params{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "days_of_week must contain values between 1 and 7"}
		}
	}
	return params, nil
}

func toOpenAPIListItem(item recordingscheduleentity.RecordingSchedule, canReadRecordings bool) openapi.RecordingSchedule {
	out := toOpenAPI(item)
	if item.Runs == nil {
		return out
	}
	runs := make([]openapi.RecordingScheduleRun, 0, len(item.Runs))
	for _, run := range item.Runs {
		entry := openapi.RecordingScheduleRun{ScheduledStart: run.ScheduledStart}
		if canReadRecordings && run.RecordingID != 0 {
			id := int64(run.RecordingID)
			entry.RecordingId = &id
		}
		if run.Outcome != "" {
			outcome := openapi.RecordingScheduleRunOutcome(run.Outcome)
			entry.Outcome = &outcome
		}
		if run.OutcomeReason != "" {
			entry.OutcomeReason = &run.OutcomeReason
		}
		runs = append(runs, entry)
	}
	out.Runs, out.RunsTruncated = &runs, &item.RunsTruncated
	return out
}

func toOpenAPI(item recordingscheduleentity.RecordingSchedule) openapi.RecordingSchedule {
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

func stringEnumPtr[T ~string](value *T) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}

func stringEnumValue[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(string(*value))
}

func uint64Value(value *int64) uint64 {
	if value == nil || *value <= 0 {
		return 0
	}
	return uint64(*value)
}

func uint32Value(value *int) uint32 {
	if value == nil || *value <= 0 {
		return 0
	}
	return uint32(*value)
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
