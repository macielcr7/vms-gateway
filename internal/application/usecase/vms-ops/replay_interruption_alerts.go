package vmsops

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
)

func (u Usecase) emitReplayInterruptedAlert(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64, replay *replaysessionentity.ReplaySession) {
	if u.Alerts == nil || replaySessionID == 0 {
		return
	}

	resourceType := "replay_session"
	resourceID := replaySessionID
	u.emitAlert(ctx, rctx, alertrepo.UpsertInput{
		AlertType:    "REPLAY_INTERRUPTED",
		Severity:     "medium",
		Title:        "Replay interrompido",
		Message:      "O replay falhou antes da conclusão. Use o recover explícito para reabrir a mesma janela em uma nova sessão.",
		Source:       "vms-gateway",
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})

	if replay == nil {
		return
	}

	if replay.DvrID != 0 {
		dvrResourceType := "dvr"
		dvrResourceID := replay.DvrID
		u.emitAlert(ctx, rctx, alertrepo.UpsertInput{
			AlertType:    "REPLAY_INTERRUPTED",
			Severity:     "medium",
			Title:        "Replay interrompido",
			Message:      fmt.Sprintf("o DVR %d teve um replay interrompido antes da conclusão.", replay.DvrID),
			Source:       "vms-gateway",
			ResourceType: &dvrResourceType,
			ResourceID:   &dvrResourceID,
		})
	}

	if replay.CameraID == 0 {
		return
	}

	cameraResourceType := "camera"
	cameraResourceID := replay.CameraID
	u.emitAlert(ctx, rctx, alertrepo.UpsertInput{
		AlertType:    "REPLAY_INTERRUPTED",
		Severity:     "medium",
		Title:        "Replay interrompido",
		Message:      fmt.Sprintf("o replay da câmera %d falhou antes da conclusão.", replay.CameraID),
		Source:       "vms-gateway",
		ResourceType: &cameraResourceType,
		ResourceID:   &cameraResourceID,
	})
}
