package recording_schedule

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type ListFilter struct {
	From       *time.Time
	To         *time.Time
	ScheduleID uint64
	DvrID      uint64
	CameraID   uint64
	Status     string
	Enabled    *bool
	Query      string
}

type Params struct {
	DvrID         uint64
	CameraID      uint64
	UserID        uint64
	ScheduleName  string
	ProfileID     uint64
	RetentionDays uint32
	Enabled       bool
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
	Status        string
}

type Repository interface {
	ListRecordingSchedules(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter, p pagination.Pagination) ([]recordingscheduleentity.RecordingSchedule, pagination.Meta, error)
	CreateRecordingSchedule(ctx context.Context, rctx requestcontext.RequestContext, params Params) (recordingscheduleentity.RecordingSchedule, error)
	UpdateRecordingSchedule(ctx context.Context, rctx requestcontext.RequestContext, scheduleID uint64, params Params) (recordingscheduleentity.RecordingSchedule, error)
	DeleteRecordingSchedule(ctx context.Context, rctx requestcontext.RequestContext, scheduleID uint64) (bool, error)
}
