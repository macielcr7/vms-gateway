package vmsops

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	schedule "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func (u Usecase) ListRecordingCoverage(ctx context.Context, rctx requestcontext.RequestContext, f schedule.CoverageFilter) (schedule.CoverageReport, error) {
	if f.From.IsZero() || !f.To.After(f.From) || f.To.Sub(f.From) > 31*24*time.Hour ||
		f.PageSize > schedule.MaxCoveragePageSize ||
		(f.PageToken != "" && (f.PageSize == 0 || !schedule.ValidCoveragePageToken(f.PageToken))) {
		return schedule.CoverageReport{}, interfaces.ErrInvalidArgument
	}
	reader, ok := u.RecordingSchedules.(schedule.CoverageReader)
	if !ok {
		return schedule.CoverageReport{}, interfaces.ErrUnavailable
	}
	return reader.ListCoverage(ctx, rctx, f)
}
