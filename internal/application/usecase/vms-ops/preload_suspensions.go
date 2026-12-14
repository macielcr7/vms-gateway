package vmsops

import (
	"context"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

// Avoid fetching credentials or handing them to an Engine when the SDK explicitly
// rejected them. This also protects a cold Engine before its local backoff starts.
func (u Usecase) preloadSuspensions(ctx context.Context, rctx requestcontext.RequestContext) (map[uint64]time.Time, error) {
	if u.Alerts == nil {
		return nil, nil
	}
	const pageSize = uint32(500)
	resolved, kind, source := false, "DVR_OFFLINE", "vms-engine"
	filter := alertrepo.ListFilter{Resolved: &resolved, Source: &source, AlertType: &kind, Limit: pageSize}
	suspended := make(map[uint64]time.Time)
	for {
		alerts, err := u.Alerts.ListAlerts(ctx, rctx, filter)
		if err != nil {
			return nil, err
		}
		for _, a := range alerts {
			if a.Resolved || a.ResourceID == nil || a.ResourceType == nil || *a.ResourceType != "dvr" || a.Source != "vms-engine" || a.AlertType != "DVR_OFFLINE" || !loginRejected(a.Message) {
				continue
			}
			id := *a.ResourceID
			if prev, ok := suspended[id]; !ok || a.UpdatedAt.After(prev) {
				suspended[id] = a.UpdatedAt
			}
		}
		if len(alerts) < int(pageSize) {
			return suspended, nil
		}
		if filter.Offset > ^uint32(0)-pageSize {
			return nil, interfaces.ErrUnavailable
		}
		filter.Offset += pageSize
	}
}

// Match discrete SDK reason tokens, including legacy messages with a description.
func loginRejected(message string) bool {
	for _, code := range strings.FieldsFunc(message, func(c rune) bool { return c != '_' && (c < 'a' || c > 'z') && (c < '0' || c > '9') }) {
		switch code {
		case "dvr_login_password_invalid", "dvr_login_password_expired", "dvr_login_password_change_required",
			"dvr_login_user_locked", "dvr_login_locked", "dvr_login_blacklisted", "dvr_login_user_not_found",
			"dvr_login_username_not_found", "dvr_login_permission_denied", "dvr_login_client_not_authorized":
			return true
		}
	}
	return false
}
