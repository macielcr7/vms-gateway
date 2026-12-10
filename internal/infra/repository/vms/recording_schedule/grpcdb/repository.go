package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListRecordingSchedules(ctx context.Context, rctx requestcontext.RequestContext, filter recordingschedulerepo.ListFilter, p pagination.Pagination) ([]recordingscheduleentity.RecordingSchedule, pagination.Meta, error) {
	req := &mediapb.ListRecordingSchedulesRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		Page:       p.Page,
		PerPage:    p.PerPage,
		Sort:       p.Sort,
		Order:      p.Order,
		Query:      p.Query,
		ScheduleId: filter.ScheduleID,
		DvrId:      filter.DvrID,
		CameraId:   filter.CameraID,
		Status:     filter.Status,
	}
	if filter.Enabled != nil {
		req.Enabled = filter.Enabled
	}
	resp, err := r.client.Media.ListRecordingSchedules(ctx, req)
	if err != nil {
		return nil, pagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	items := make([]recordingscheduleentity.RecordingSchedule, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapRecordingSchedule(item)
		if mapErr != nil {
			return nil, pagination.Meta{}, mapErr
		}
		items = append(items, mapped)
	}

	return items, pagination.Meta{
		Page:    resp.GetPage(),
		PerPage: resp.GetPerPage(),
		Total:   resp.GetTotal(),
	}, nil
}

func (r *Repository) CreateRecordingSchedule(ctx context.Context, rctx requestcontext.RequestContext, params recordingschedulerepo.Params) (recordingscheduleentity.RecordingSchedule, error) {
	resp, err := r.client.Media.CreateRecordingSchedule(ctx, &mediapb.CreateRecordingScheduleRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:        params.DvrID,
		CameraId:     params.CameraID,
		UserId:       params.UserID,
		ScheduleName: params.ScheduleName,
		Enabled:      params.Enabled,
		StartTime:    params.StartTime,
		EndTime:      params.EndTime,
		DaysOfWeek:   append([]uint32(nil), params.DaysOfWeek...),
		Status:       params.Status,
	})
	if err != nil {
		return recordingscheduleentity.RecordingSchedule{}, grpcdbshared.MapGRPCError(err)
	}
	return mapRecordingSchedule(resp.GetRecordingSchedule())
}

func (r *Repository) UpdateRecordingSchedule(ctx context.Context, rctx requestcontext.RequestContext, scheduleID uint64, params recordingschedulerepo.Params) (recordingscheduleentity.RecordingSchedule, error) {
	resp, err := r.client.Media.UpdateRecordingSchedule(ctx, &mediapb.UpdateRecordingScheduleRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		ScheduleId:   scheduleID,
		DvrId:        params.DvrID,
		CameraId:     params.CameraID,
		UserId:       params.UserID,
		ScheduleName: params.ScheduleName,
		Enabled:      params.Enabled,
		StartTime:    params.StartTime,
		EndTime:      params.EndTime,
		DaysOfWeek:   append([]uint32(nil), params.DaysOfWeek...),
		Status:       params.Status,
	})
	if err != nil {
		return recordingscheduleentity.RecordingSchedule{}, grpcdbshared.MapGRPCError(err)
	}
	return mapRecordingSchedule(resp.GetRecordingSchedule())
}

func (r *Repository) DeleteRecordingSchedule(ctx context.Context, rctx requestcontext.RequestContext, scheduleID uint64) (bool, error) {
	resp, err := r.client.Media.DeleteRecordingSchedule(ctx, &mediapb.DeleteRecordingScheduleRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		ScheduleId: scheduleID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func mapRecordingSchedule(item *mediapb.RecordingSchedule) (recordingscheduleentity.RecordingSchedule, error) {
	if item == nil {
		return recordingscheduleentity.RecordingSchedule{}, fmt.Errorf("missing recording schedule in response")
	}
	profileID := item.GetEffectiveProfileId()
	retentionDays := item.GetEffectiveRetentionDays()
	return recordingscheduleentity.RecordingSchedule{
		ID:            item.GetId(),
		DvrID:         item.GetDvrId(),
		CameraID:      item.GetCameraId(),
		UserID:        item.GetUserId(),
		ScheduleName:  item.GetScheduleName(),
		ProfileID:     profileID,
		RetentionDays: retentionDays,
		Enabled:       item.GetEnabled(),
		StartTime:     item.GetStartTime(),
		EndTime:       item.GetEndTime(),
		DaysOfWeek:    append([]uint32(nil), item.GetDaysOfWeek()...),
		Status:        item.GetStatus(),
		LastRunTime:   grpcdbshared.TsToTime(item.GetLastRunTime()),
		NextRunTime:   grpcdbshared.TsToTime(item.GetNextRunTime()),
		CreatedAt:     grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:     grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}, nil
}
