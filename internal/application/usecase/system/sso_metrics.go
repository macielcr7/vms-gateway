package system

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
)

// CountSSODenials counts recorded policy denials over the preceding 24 hours.
func (u Usecase) CountSSODenials(ctx context.Context, rctx requestcontext.RequestContext, now time.Time) (uint64, error) {
	if u.ActivityLogs == nil {
		return 0, interfaces.ErrUnavailable
	}
	return u.ActivityLogs.CountActivityLogs(ctx, rctx, activitylogrepo.ListFilter{Action: "auth.sso.denied", CreatedSince: now.UTC().Add(-24 * time.Hour)})
}
