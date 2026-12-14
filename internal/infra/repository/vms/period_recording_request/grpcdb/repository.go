package grpcdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	periodrecordingrequestentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/period_recording_request"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	periodrecordingrequestrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/period_recording_request"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func toPortsStatus(status mediapb.PeriodRecordingStatus) string {
	switch status {
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_PENDING:
		return "pending"
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_SCHEDULED:
		return "scheduled"
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_PROCESSING:
		return "processing"
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_COMPLETED:
		return "completed"
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_FAILED:
		return "failed"
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_CANCELED:
		return "canceled"
	default:
		return ""
	}
}

func toProtoStatus(status string) (mediapb.PeriodRecordingStatus, error) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_UNSPECIFIED, nil
	case "pending":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_PENDING, nil
	case "scheduled":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_SCHEDULED, nil
	case "processing":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_PROCESSING, nil
	case "completed":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_COMPLETED, nil
	case "failed":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_FAILED, nil
	case "canceled":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_CANCELED, nil
	default:
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_UNSPECIFIED, fmt.Errorf("invalid period recording request status: %q", status)
	}
}

func mapEntity(item *mediapb.PeriodRecording) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	if item == nil {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, fmt.Errorf("missing period_recording in response")
	}
	return periodrecordingrequestentity.PeriodRecordingRequest{
		ID:              item.GetId(),
		DvrID:           item.GetDvrId(),
		CameraID:        item.GetCameraId(),
		UserID:          item.GetUserId(),
		StartTime:       grpcdbshared.TsToTime(item.GetStartTime()),
		EndTime:         grpcdbshared.TsToTime(item.GetEndTime()),
		ReleaseAt:       grpcdbshared.TsToTime(item.GetReleaseAt()),
		Status:          toPortsStatus(item.GetStatus()),
		StatusMessage:   strings.TrimSpace(item.GetStatusMessage()),
		MediaState:      item.GetMediaState(),
		ReplaySessionID: item.GetReplaySessionId(),
	}, nil
}

func (r *Repository) ListPeriodRecordingRequests(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, filter periodrecordingrequestrepo.ListFilter) ([]periodrecordingrequestentity.PeriodRecordingRequest, domainpagination.Meta, error) {
	status, err := toProtoStatus(filter.Status)
	if err != nil {
		return nil, domainpagination.Meta{}, err
	}

	resp, err := r.client.Media.ListPeriodRecordings(ctx, &mediapb.ListPeriodRecordingsRequest{
		Context:  grpcdbshared.ToCommonRequestContext(rctx),
		From:     grpcdbshared.TimeToTsOptional(filter.From),
		To:       grpcdbshared.TimeToTsOptional(filter.To),
		Page:     p.Page,
		PerPage:  p.PerPage,
		Sort:     p.Sort,
		Order:    p.Order,
		Query:    p.Query,
		DvrId:    filter.DvrID,
		CameraId: filter.CameraID,
		UserId:   filter.UserID,
		Status:   status,
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	if (filter.From != nil || filter.To != nil) && !resp.GetTimeWindowApplied() {
		return nil, domainpagination.Meta{}, interfaces.ErrUnavailable
	}
	items := make([]periodrecordingrequestentity.PeriodRecordingRequest, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapEntity(item)
		if mapErr != nil {
			return nil, domainpagination.Meta{}, mapErr
		}
		items = append(items, mapped)
	}

	return items, domainpagination.Meta{Page: resp.GetPage(), PerPage: resp.GetPerPage(), Total: resp.GetTotal()}, nil
}

func (r *Repository) CreatePeriodRecordingRequest(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, start, end, releaseAt time.Time, assisted bool) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	if assisted {
		resp, err := r.client.Media.CreateTimelineRecovery(ctx, &mediapb.CreateTimelineRecoveryRequest{
			Context: grpcdbshared.ToCommonRequestContext(rctx), DvrId: dvrID, CameraId: cameraID, UserId: userID,
			StartTime: timestamppb.New(start.UTC()), EndTime: timestamppb.New(end.UTC()),
		})
		if err != nil {
			mapped := grpcdbshared.MapGRPCError(err)
			if errors.Is(mapped, interfaces.ErrNotImplemented) {
				mapped = interfaces.ErrUnavailable
			}
			return periodrecordingrequestentity.PeriodRecordingRequest{}, mapped
		}
		return mapEntity(resp.GetPeriodRecording())
	}
	resp, err := r.client.Media.CreatePeriodRecording(ctx, &mediapb.CreatePeriodRecordingRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:     dvrID,
		CameraId:  cameraID,
		UserId:    userID,
		StartTime: timestamppb.New(start.UTC()),
		EndTime:   timestamppb.New(end.UTC()),
		ReleaseAt: timestamppb.New(releaseAt.UTC()),
	})
	if err != nil {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, grpcdbshared.MapGRPCError(err)
	}
	return mapEntity(resp.GetPeriodRecording())
}

func (r *Repository) GetPeriodRecordingRequest(ctx context.Context, rctx requestcontext.RequestContext, requestID uint64) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	resp, err := r.client.Media.GetPeriodRecording(ctx, &mediapb.GetPeriodRecordingRequest{
		Context:           grpcdbshared.ToCommonRequestContext(rctx),
		PeriodRecordingId: requestID,
	})
	if err != nil {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, grpcdbshared.MapGRPCError(err)
	}
	return mapEntity(resp.GetPeriodRecording())
}

var _ periodrecordingrequestrepo.Repository = (*Repository)(nil)
