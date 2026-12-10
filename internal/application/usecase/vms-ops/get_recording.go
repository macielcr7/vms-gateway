package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

func (u Usecase) GetRecording(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64) (recordingentity.Recording, error) {
	if u.Recordings == nil {
		return recordingentity.Recording{}, interfaces.ErrUnavailable
	}
	if recordingID == 0 {
		return recordingentity.Recording{}, interfaces.ErrInvalidArgument
	}
	return u.Recordings.GetRecording(ctx, rctx, recordingID)
}
