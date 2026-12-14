package grpcdb

import (
	"context"
	"fmt"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func toPortsReplayStatus(s commonpb.ReplayStatus) string {
	switch s {
	case commonpb.ReplayStatus_REPLAY_STATUS_PENDING:
		return "pending"
	case commonpb.ReplayStatus_REPLAY_STATUS_DOWNLOADING:
		return "downloading"
	case commonpb.ReplayStatus_REPLAY_STATUS_COMPLETED:
		return "completed"
	case commonpb.ReplayStatus_REPLAY_STATUS_FAILED:
		return "failed"
	default:
		return ""
	}
}

func toPortsConversionStatus(s commonpb.ConversionStatus) string {
	switch s {
	case commonpb.ConversionStatus_CONVERSION_STATUS_PENDING:
		return "pending"
	case commonpb.ConversionStatus_CONVERSION_STATUS_QUEUED:
		return "queued"
	case commonpb.ConversionStatus_CONVERSION_STATUS_CONVERTING:
		return "converting"
	case commonpb.ConversionStatus_CONVERSION_STATUS_COMPLETED:
		return "completed"
	case commonpb.ConversionStatus_CONVERSION_STATUS_FAILED:
		return "failed"
	case commonpb.ConversionStatus_CONVERSION_STATUS_SKIPPED:
		return "skipped"
	default:
		return ""
	}
}

func mapReplaySessionEntity(item *mediapb.ReplaySession) (replaysession.ReplaySession, error) {
	if item == nil {
		return replaysession.ReplaySession{}, fmt.Errorf("missing replay_session in response")
	}
	return replaysession.ReplaySession{
		ID:                   item.Id,
		DvrID:                item.DvrId,
		CameraID:             item.CameraId,
		UserID:               item.UserId,
		StartTime:            grpcdbshared.TsToTime(item.StartTime),
		EndTime:              grpcdbshared.TsToTime(item.EndTime),
		Status:               toPortsReplayStatus(item.Status),
		FilePath:             item.FilePath,
		ConversionStatus:     toPortsConversionStatus(item.ConversionStatus),
		ConversionGeneration: item.ConversionGeneration,
		CaptureGeneration:    item.GetCaptureGeneration(),
		SourceFrameRate:      item.GetSourceFrameRate(),
		Mp4FilePath:          item.Mp4FilePath,
		Mp4DurationSeconds:   grpcdbshared.MeasuredMP4Duration(item.GetMp4DurationSeconds()),
	}, nil
}

func (r *Repository) ListReplaySessions(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, filter replaysessionrepo.ListFilter) ([]replaysession.ReplaySession, domainpagination.Meta, error) {
	status := commonpb.ReplayStatus_REPLAY_STATUS_UNSPECIFIED
	switch filter.Status {
	case "pending":
		status = commonpb.ReplayStatus_REPLAY_STATUS_PENDING
	case "downloading":
		status = commonpb.ReplayStatus_REPLAY_STATUS_DOWNLOADING
	case "completed":
		status = commonpb.ReplayStatus_REPLAY_STATUS_COMPLETED
	case "failed":
		status = commonpb.ReplayStatus_REPLAY_STATUS_FAILED
	}

	resp, err := r.client.Media.ListReplaySessions(ctx, &mediapb.ListReplaySessionsRequest{
		Context:  grpcdbshared.ToCommonRequestContext(rctx),
		Page:     p.Page,
		PerPage:  p.PerPage,
		Sort:     p.Sort,
		Order:    p.Order,
		Query:    p.Query,
		DvrId:    filter.DvrID,
		CameraId: filter.CameraID,
		Status:   status,
		From:     grpcdbshared.TimeToTsOptional(filter.From),
		To:       grpcdbshared.TimeToTsOptional(filter.To),
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	// Older servers ignore unknown protobuf fields and return an unfiltered
	// total. Never present their result as a valid timeline, even on empty pages.
	if (filter.From != nil || filter.To != nil) && !resp.GetTimeWindowApplied() {
		return nil, domainpagination.Meta{}, interfaces.ErrUnavailable
	}
	items := make([]replaysession.ReplaySession, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapReplaySessionEntity(item)
		if mapErr != nil {
			return nil, domainpagination.Meta{}, mapErr
		}
		items = append(items, mapped)
	}

	return items, domainpagination.Meta{Page: resp.GetPage(), PerPage: resp.GetPerPage(), Total: resp.GetTotal()}, nil
}

func (r *Repository) CreateReplaySession(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, start, end time.Time, filePath string) (replaysession.ReplaySession, error) {
	resp, err := r.client.Media.CreateReplaySession(ctx, &mediapb.CreateReplaySessionRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:     dvrID,
		CameraId:  cameraID,
		UserId:    userID,
		StartTime: timestamppb.New(start),
		EndTime:   timestamppb.New(end),
		FilePath:  filePath,
	})
	if err != nil {
		return replaysession.ReplaySession{}, grpcdbshared.MapGRPCError(err)
	}
	return mapReplaySessionEntity(resp.GetReplaySession())
}

func (r *Repository) GetReplaySession(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64) (replaysession.ReplaySession, error) {
	resp, err := r.client.Media.GetReplaySession(ctx, &mediapb.GetReplaySessionRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		ReplaySessionId: replaySessionID,
	})
	if err != nil {
		return replaysession.ReplaySession{}, grpcdbshared.MapGRPCError(err)
	}
	return mapReplaySessionEntity(resp.GetReplaySession())
}

func (r *Repository) UpdateReplaySessionStatus(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64, status, conversionError, sourceFrameRate string) error {
	st := toCommonReplayStatus(status)
	req := &mediapb.UpdateReplaySessionRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		ReplaySessionId: replaySessionID,
		Status:          &st,
	}
	if conversionError != "" {
		req.ConversionError = &conversionError
	}
	if sourceFrameRate != "" {
		req.SourceFrameRate = &sourceFrameRate
	}
	_, err := r.client.Media.UpdateReplaySession(ctx, req)
	return grpcdbshared.MapGRPCError(err)
}

func toCommonReplayStatus(status string) commonpb.ReplayStatus {
	switch status {
	case "pending":
		return commonpb.ReplayStatus_REPLAY_STATUS_PENDING
	case "downloading":
		return commonpb.ReplayStatus_REPLAY_STATUS_DOWNLOADING
	case "completed":
		return commonpb.ReplayStatus_REPLAY_STATUS_COMPLETED
	case "failed":
		return commonpb.ReplayStatus_REPLAY_STATUS_FAILED
	default:
		return commonpb.ReplayStatus_REPLAY_STATUS_UNSPECIFIED
	}
}

func (r *Repository) UpdateReplaySessionConversion(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64, patch vmsopsuc.ConversionUpdatePatch) (bool, error) {
	statusValue, ok := toCommonConversionStatus(patch.ConversionStatus)
	if !ok {
		return false, fmt.Errorf("invalid conversion status: %q", patch.ConversionStatus)
	}

	req := &mediapb.UpdateReplaySessionRequest{
		Context:                      grpcdbshared.ToCommonRequestContext(rctx),
		ReplaySessionId:              replaySessionID,
		ConversionStatus:             &statusValue,
		ExpectedConversionGeneration: patch.ExpectedConversionGeneration,
	}

	if patch.ExpectedConversionStatus != nil {
		expectedValue, ok := toCommonConversionStatus(*patch.ExpectedConversionStatus)
		if !ok {
			return false, fmt.Errorf("invalid expected conversion status: %q", *patch.ExpectedConversionStatus)
		}
		req.ExpectedConversionStatus = &expectedValue
	}

	resp, err := r.client.Media.UpdateReplaySession(ctx, req)
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetUpdated(), nil
}

func (r *Repository) ReserveReplayRecovery(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID, expectedGeneration uint64) (replaysession.ReplaySession, bool, error) {
	resp, err := r.client.Media.ReserveReplayRecovery(ctx, &mediapb.ReserveReplayRecoveryRequest{
		Context:                   grpcdbshared.ToCommonRequestContext(rctx),
		ReplaySessionId:           replaySessionID,
		ExpectedCaptureGeneration: expectedGeneration,
	})
	if err != nil {
		return replaysession.ReplaySession{}, false, grpcdbshared.MapGRPCError(err)
	}
	session, err := mapReplaySessionEntity(resp.GetReplaySession())
	return session, resp.GetReserved(), err
}

func (r *Repository) UpdateReplayCapture(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID, generation uint64, status, captureError, sourceFrameRate string) (replaysessionrepo.CaptureResult, error) {
	resp, err := r.client.Media.UpdateReplayCapture(ctx, &mediapb.UpdateReplayCaptureRequest{
		Context:           grpcdbshared.ToCommonRequestContext(rctx),
		ReplaySessionId:   replaySessionID,
		CaptureGeneration: generation,
		Status:            toCommonReplayStatus(status),
		Error:             captureError,
		SourceFrameRate:   sourceFrameRate,
	})
	if err != nil {
		return replaysessionrepo.CaptureResult{}, grpcdbshared.MapGRPCError(err)
	}
	return replaysessionrepo.CaptureResult{Accepted: resp.GetAccepted(), Changed: resp.GetChanged()}, nil
}

func toCommonConversionStatus(value string) (commonpb.ConversionStatus, bool) {
	switch value {
	case "pending":
		return commonpb.ConversionStatus_CONVERSION_STATUS_PENDING, true
	case "queued":
		return commonpb.ConversionStatus_CONVERSION_STATUS_QUEUED, true
	case "converting":
		return commonpb.ConversionStatus_CONVERSION_STATUS_CONVERTING, true
	case "completed":
		return commonpb.ConversionStatus_CONVERSION_STATUS_COMPLETED, true
	case "failed":
		return commonpb.ConversionStatus_CONVERSION_STATUS_FAILED, true
	case "skipped":
		return commonpb.ConversionStatus_CONVERSION_STATUS_SKIPPED, true
	default:
		return commonpb.ConversionStatus_CONVERSION_STATUS_UNSPECIFIED, false
	}
}
