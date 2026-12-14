package grpcdb

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	schedule "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
	shared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	pb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func recoveryTime(ts *timestamppb.Timestamp) *time.Time {
	if !ts.IsValid() {
		return nil
	}
	at := ts.AsTime()
	return &at
}

func (r *Repository) ListCoverage(ctx context.Context, rctx requestcontext.RequestContext, f schedule.CoverageFilter) (schedule.CoverageReport, error) {
	resp, err := r.client.Media.ListRecordingCoverage(ctx, &pb.ListRecordingCoverageRequest{
		Context:       shared.ToCommonRequestContext(rctx),
		From:          timestamppb.New(f.From),
		To:            timestamppb.New(f.To),
		CondominiumId: f.CondominiumID,
		DvrId:         f.DvrID,
		CameraId:      f.CameraID,
		PageSize:      f.PageSize,
		PageToken:     f.PageToken,
	})
	if err != nil {
		return schedule.CoverageReport{}, shared.MapGRPCError(err)
	}
	if resp.GetTruncated() {
		return schedule.CoverageReport{Truncated: true}, nil
	}
	if (f.PageSize > 0 && len(resp.GetItems()) > int(f.PageSize)) ||
		(resp.GetNextPageToken() != "" && (f.PageSize == 0 || !schedule.ValidCoveragePageToken(resp.GetNextPageToken()))) {
		return schedule.CoverageReport{}, interfaces.ErrUnavailable
	}
	result := schedule.CoverageReport{NextPageToken: resp.GetNextPageToken()}
	for _, row := range resp.GetItems() {
		if row.GetCameraId() == 0 || !row.GetScheduledStart().IsValid() || !row.GetScheduledEnd().IsValid() ||
			(f.CameraID != 0 && f.CameraID != row.CameraId) || (f.DvrID != 0 && f.DvrID != row.DvrId) || (f.CondominiumID != 0 && f.CondominiumID != row.CondominiumId) {
			return schedule.CoverageReport{}, interfaces.ErrUnavailable
		}
		item := schedule.Observation{
			ScheduleID: row.ScheduleId,
			Start:      row.ScheduledStart.AsTime(),
			End:        row.ScheduledEnd.AsTime(),
			State:      row.State, RecoveryReason: row.RecoveryReason, RecoveryCheckedAt: recoveryTime(row.RecoveryCheckedAt), RecoveryNextAt: recoveryTime(row.RecoveryNextAt),
			CondominiumID:   row.CondominiumId,
			CondominiumName: row.CondominiumName,
			DvrID:           row.DvrId,
			DvrName:         row.DvrName,
			CameraID:        row.CameraId,
			CameraName:      row.CameraName,
		}
		if row.ObservedAt != nil {
			at := row.ObservedAt.AsTime()
			item.ObservedAt = &at
		}
		for _, gap := range row.Gaps {
			item.Gaps = append(item.Gaps, schedule.Gap{Start: gap.GetStart().AsTime(), End: gap.GetEnd().AsTime()})
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}
