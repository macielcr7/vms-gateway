package grpcdb

import (
	"context"
	"fmt"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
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

func toCommonRecordingType(s recording.RecordingType) commonpb.RecordingType {
	switch s {
	case recording.RecordingTypeManual:
		return commonpb.RecordingType_RECORDING_TYPE_MANUAL
	case recording.RecordingTypeMotion:
		return commonpb.RecordingType_RECORDING_TYPE_MOTION
	case recording.RecordingTypeScheduled:
		return commonpb.RecordingType_RECORDING_TYPE_SCHEDULED
	default:
		return commonpb.RecordingType_RECORDING_TYPE_UNSPECIFIED
	}
}

func toPortsRecordingType(s commonpb.RecordingType) recording.RecordingType {
	switch s {
	case commonpb.RecordingType_RECORDING_TYPE_MANUAL:
		return recording.RecordingTypeManual
	case commonpb.RecordingType_RECORDING_TYPE_MOTION:
		return recording.RecordingTypeMotion
	case commonpb.RecordingType_RECORDING_TYPE_SCHEDULED:
		return recording.RecordingTypeScheduled
	default:
		return recording.RecordingTypeUnspecified
	}
}

func toPortsRecordingStatus(s commonpb.RecordingStatus) string {
	switch s {
	case commonpb.RecordingStatus_RECORDING_STATUS_PENDING:
		return "pending"
	case commonpb.RecordingStatus_RECORDING_STATUS_PROCESSING:
		return "processing"
	case commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED:
		return "completed"
	case commonpb.RecordingStatus_RECORDING_STATUS_FAILED:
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

func mapRecordingEntity(item *mediapb.Recording) (recording.Recording, error) {
	if item == nil {
		return recording.Recording{}, fmt.Errorf("missing recording in response")
	}
	return recording.Recording{
		ID:                     item.Id,
		DvrID:                  item.DvrId,
		CameraID:               item.CameraId,
		UserID:                 item.UserId,
		FilePath:               item.FilePath,
		Mp4FilePath:            item.Mp4FilePath,
		Mp4DurationSeconds:     grpcdbshared.MeasuredMP4Duration(item.GetMp4DurationSeconds()),
		DurationSeconds:        item.DurationSeconds,
		StartTime:              grpcdbshared.TsToTime(item.StartTime),
		EndTime:                grpcdbshared.TsToTime(item.EndTime),
		RecordingType:          toPortsRecordingType(item.RecordingType),
		Status:                 toPortsRecordingStatus(item.Status),
		ConversionStatus:       toPortsConversionStatus(item.ConversionStatus),
		ConversionGeneration:   item.ConversionGeneration,
		SourceFrameRate:        item.GetSourceFrameRate(),
		CapturedDurationMS:     item.CapturedDurationMs,
		StatusMessage:          item.StatusMessage,
		ReplacementRecordingID: item.ReplacementRecordingId,
		RootRecordingID:        item.RootRecordingId,
		ContinuationGeneration: item.GetContinuationGeneration(),
	}, nil
}

func (r *Repository) ListRecordings(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, filter recordingrepo.ListFilter) ([]recording.Recording, domainpagination.Meta, error) {
	status := commonpb.RecordingStatus_RECORDING_STATUS_UNSPECIFIED
	switch filter.Status {
	case "pending":
		status = commonpb.RecordingStatus_RECORDING_STATUS_PENDING
	case "processing":
		status = commonpb.RecordingStatus_RECORDING_STATUS_PROCESSING
	case "completed":
		status = commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED
	case "failed":
		status = commonpb.RecordingStatus_RECORDING_STATUS_FAILED
	}

	resp, err := r.client.Media.ListRecordings(ctx, &mediapb.ListRecordingsRequest{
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
	items := make([]recording.Recording, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapRecordingEntity(item)
		if mapErr != nil {
			return nil, domainpagination.Meta{}, mapErr
		}
		items = append(items, mapped)
	}

	return items, domainpagination.Meta{Page: resp.GetPage(), PerPage: resp.GetPerPage(), Total: resp.GetTotal()}, nil
}

func (r *Repository) CreateRecording(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, recordingType recording.RecordingType, start, end time.Time, durationSeconds uint32, filePath string) (recording.Recording, error) {
	resp, err := r.client.Media.CreateRecording(ctx, &mediapb.CreateRecordingRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:           dvrID,
		CameraId:        cameraID,
		UserId:          userID,
		RecordingType:   toCommonRecordingType(recordingType),
		StartTime:       timestamppb.New(start),
		EndTime:         timestamppb.New(end),
		DurationSeconds: durationSeconds,
		FilePath:        filePath,
	})
	if err != nil {
		return recording.Recording{}, grpcdbshared.MapGRPCError(err)
	}
	return mapRecordingEntity(resp.GetRecording())
}

func (r *Repository) GetRecording(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64) (recording.Recording, error) {
	resp, err := r.client.Media.GetRecording(ctx, &mediapb.GetRecordingRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		RecordingId: recordingID,
	})
	if err != nil {
		return recording.Recording{}, grpcdbshared.MapGRPCError(err)
	}
	return mapRecordingEntity(resp.GetRecording())
}

func (r *Repository) UpdateRecordingStatus(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64, status, statusMessage, sourceFrameRate string, capturedDurationMS *uint64) error {
	st := toCommonRecordingStatus(status)
	req := &mediapb.UpdateRecordingRequest{
		Context:       grpcdbshared.ToCommonRequestContext(rctx),
		RecordingId:   recordingID,
		Status:        &st,
		StatusMessage: &statusMessage,
	}
	req.CapturedDurationMs = capturedDurationMS
	if sourceFrameRate != "" {
		req.SourceFrameRate = &sourceFrameRate
	}
	_, err := r.client.Media.UpdateRecording(ctx, req)
	return grpcdbshared.MapGRPCError(err)
}

func toCommonRecordingStatus(status string) commonpb.RecordingStatus {
	switch status {
	case "pending":
		return commonpb.RecordingStatus_RECORDING_STATUS_PENDING
	case "processing":
		return commonpb.RecordingStatus_RECORDING_STATUS_PROCESSING
	case "completed":
		return commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED
	case "failed":
		return commonpb.RecordingStatus_RECORDING_STATUS_FAILED
	default:
		return commonpb.RecordingStatus_RECORDING_STATUS_UNSPECIFIED
	}
}

func (r *Repository) UpdateRecordingContinuation(ctx context.Context, rctx requestcontext.RequestContext, recordingID, generation uint64, startToken, status, message, sourceFrameRate string, capturedDurationMS *uint64) (bool, bool, error) {
	resp, err := r.client.Media.UpdateRecordingContinuation(ctx, &mediapb.UpdateRecordingContinuationRequest{
		Context:                grpcdbshared.ToCommonRequestContext(rctx),
		RecordingId:            recordingID,
		ContinuationGeneration: generation,
		StartToken:             startToken,
		Status:                 toCommonRecordingStatus(status),
		StatusMessage:          message,
		SourceFrameRate:        sourceFrameRate,
		CapturedDurationMs:     capturedDurationMS,
	})
	return resp.GetAccepted(), resp.GetChanged(), grpcdbshared.MapGRPCError(err)
}

func (r *Repository) UpdateRecordingConversion(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64, patch vmsopsuc.ConversionUpdatePatch) (bool, error) {
	statusValue, ok := toCommonConversionStatus(patch.ConversionStatus)
	if !ok {
		return false, fmt.Errorf("invalid conversion status: %q", patch.ConversionStatus)
	}

	req := &mediapb.UpdateRecordingRequest{
		Context:                      grpcdbshared.ToCommonRequestContext(rctx),
		RecordingId:                  recordingID,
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

	resp, err := r.client.Media.UpdateRecording(ctx, req)
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetUpdated(), nil
}

func (r *Repository) ReserveRecordingContinuation(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64, minSeconds uint32) (recordingrepo.ContinuationReservation, error) {
	resp, err := r.client.Media.ReserveRecordingContinuation(ctx, &mediapb.ReserveRecordingContinuationRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx), RecordingId: recordingID, MinSeconds: minSeconds,
	})
	if err != nil {
		return recordingrepo.ContinuationReservation{}, grpcdbshared.MapGRPCError(err)
	}
	out := recordingrepo.ContinuationReservation{
		Claimed: resp.GetClaimed(), RemainingSeconds: resp.GetRemainingSeconds(), Message: resp.GetMessage(),
	}
	if resp.GetRecording() != nil {
		out.Recording, err = mapRecordingEntity(resp.GetRecording())
	}
	return out, err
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
