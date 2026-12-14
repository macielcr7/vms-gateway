package recordingschedules

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	schedule "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func (h Handler) GetV1VmsRecordingCoverage(c *gin.Context, p openapi.GetV1VmsRecordingCoverageParams) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_schedules.coverage", "recording_schedules.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if !h.ctx.HasOptionalPermission(r, "recordings.read") || !h.ctx.HasOptionalPermission(r, "replays.read") {
			return 0, nil, middleware.MapError(interfaces.ErrForbidden)
		}
		query := r.URL.Query()
		if err := vmsshared.ValidateMediaWindowQuery(query); err != nil {
			return 0, nil, err
		}
		for key, v := range map[string]*int64{"condominium_id": p.CondominiumId, "dvr_id": p.DvrId, "camera_id": p.CameraId} {
			if len(query[key]) > 1 || (query.Has(key) && (v == nil || *v <= 0)) {
				return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
			}
		}
		pageSize, pageToken, pageErr := coveragePagination(query)
		if pageErr != nil {
			return 0, nil, pageErr
		}
		report, err := h.ctx.Deps.VmsUC.ListRecordingCoverage(r.Context(), middleware.RequestContext(r), schedule.CoverageFilter{
			From:          p.From,
			To:            p.To,
			CondominiumID: uint64Value(p.CondominiumId),
			DvrID:         uint64Value(p.DvrId),
			CameraID:      uint64Value(p.CameraId),
			PageSize:      pageSize,
			PageToken:     pageToken,
		})
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, coverageResponse(report), nil
	})
}

func coveragePagination(query url.Values) (uint32, string, *middleware.HTTPError) {
	invalid := func() (uint32, string, *middleware.HTTPError) {
		return 0, "", middleware.MapError(interfaces.ErrInvalidArgument)
	}
	if len(query["page_size"]) > 1 || len(query["page_token"]) > 1 {
		return invalid()
	}
	var pageSize uint64
	if query.Has("page_size") {
		value, err := strconv.ParseUint(query.Get("page_size"), 10, 32)
		if err != nil || value == 0 || value > schedule.MaxCoveragePageSize {
			return invalid()
		}
		pageSize = value
	}
	var pageToken string
	if query.Has("page_token") {
		pageToken = query.Get("page_token")
		if pageSize == 0 || !schedule.ValidCoveragePageToken(pageToken) {
			return invalid()
		}
	}
	return uint32(pageSize), pageToken, nil
}

func coverageResponse(report schedule.CoverageReport) openapi.RecordingCoverageResponse {
	out := openapi.RecordingCoverageResponse{Items: make([]openapi.RecordingCoverageObservation, 0, len(report.Items)), Truncated: report.Truncated}
	if report.Truncated {
		return out
	}
	if report.NextPageToken != "" {
		out.NextPageToken = &report.NextPageToken
	}
	for _, item := range report.Items {
		row := openapi.RecordingCoverageObservation{
			ScheduleId:     int64(item.ScheduleID),
			ScheduledStart: item.Start,
			ScheduledEnd:   item.End,
			State:          openapi.RecordingCoverageObservationState(item.State),
			ObservedAt:     item.ObservedAt, RecoveryReason: recoveryText(item.RecoveryReason), RecoveryCheckedAt: item.RecoveryCheckedAt, RecoveryNextAt: item.RecoveryNextAt,
			CondominiumId:   int64(item.CondominiumID),
			CondominiumName: item.CondominiumName,
			DvrId:           int64(item.DvrID),
			DvrName:         item.DvrName,
			CameraId:        int64(item.CameraID),
			CameraName:      item.CameraName,
			Gaps:            make([]openapi.RecordingCoverageGap, 0, len(item.Gaps)),
		}
		for _, g := range item.Gaps {
			row.Gaps = append(row.Gaps, openapi.RecordingCoverageGap{Start: g.Start, End: g.End})
		}
		out.Items = append(out.Items, row)
	}
	return out
}
