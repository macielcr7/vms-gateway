package vmsops

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

const alertSourceService = "vms-gateway"

func (u Usecase) emitDvrOfflineAlert(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, operation string) {
	if dvrID == 0 {
		return
	}
	resourceType := "dvr"
	resourceID := dvrID
	u.emitAlert(ctx, rctx, alertrepo.UpsertInput{
		AlertType:    "DVR_OFFLINE",
		Severity:     alertentity.SeverityHigh,
		Title:        "DVR offline",
		Message:      fmt.Sprintf("gateway skipped %s because DVR %d is offline", operation, dvrID),
		Source:       alertSourceService,
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
}

func (u Usecase) emitCameraOfflineAlert(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, operation string) {
	if cameraID == 0 {
		return
	}
	resourceType := "camera"
	resourceID := cameraID
	u.emitAlert(ctx, rctx, alertrepo.UpsertInput{
		AlertType:    "CAMERA_OFFLINE",
		Severity:     alertentity.SeverityHigh,
		Title:        "Camera offline",
		Message:      fmt.Sprintf("gateway skipped %s because camera %d is offline", operation, cameraID),
		Source:       alertSourceService,
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
}

func (u Usecase) emitAlert(ctx context.Context, rctx requestcontext.RequestContext, input alertrepo.UpsertInput) {
	if u.Alerts == nil {
		return
	}
	_, _, _ = u.Alerts.UpsertAlert(ctx, rctx, input)
}
