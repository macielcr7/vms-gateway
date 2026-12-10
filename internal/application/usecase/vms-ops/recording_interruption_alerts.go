package vmsops

import (
	"context"
	"fmt"
	"strings"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

func (u Usecase) emitRecordingInterruptedAlert(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64, statusMessage string, recording *recordingentity.Recording) {
	if recordingID == 0 {
		return
	}

	statusMessage = strings.TrimSpace(statusMessage)
	if !isRecordingInterruptedForFailover(statusMessage) {
		return
	}

	resourceType := "recording"
	resourceID := recordingID
	u.emitAlert(ctx, rctx, alertrepo.UpsertInput{
		AlertType:    "RECORDING_INTERRUPTED",
		Severity:     alertentity.SeverityHigh,
		Title:        "Recording interrupted",
		Message:      fmt.Sprintf("recording %d failed during distributed handoff: %s", recordingID, statusMessage),
		Source:       alertSourceService,
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})

	if recording == nil {
		return
	}

	if recording.DvrID != 0 {
		dvrResourceType := "dvr"
		dvrResourceID := recording.DvrID
		u.emitAlert(ctx, rctx, alertrepo.UpsertInput{
			AlertType:    "RECORDING_INTERRUPTED",
			Severity:     alertentity.SeverityHigh,
			Title:        "Gravação interrompida",
			Message:      fmt.Sprintf("o DVR %d teve uma gravação interrompida durante failover: %s", recording.DvrID, statusMessage),
			Source:       alertSourceService,
			ResourceType: &dvrResourceType,
			ResourceID:   &dvrResourceID,
		})
	}

	if recording.CameraID == 0 {
		return
	}

	cameraResourceType := "camera"
	cameraResourceID := recording.CameraID
	u.emitAlert(ctx, rctx, alertrepo.UpsertInput{
		AlertType:    "RECORDING_INTERRUPTED",
		Severity:     alertentity.SeverityHigh,
		Title:        "Gravação interrompida",
		Message:      fmt.Sprintf("a câmera %d teve a gravação interrompida durante failover: %s", recording.CameraID, statusMessage),
		Source:       alertSourceService,
		ResourceType: &cameraResourceType,
		ResourceID:   &cameraResourceID,
	})
}
