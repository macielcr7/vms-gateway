package recording

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type ListFilter struct {
	DvrID    uint64
	CameraID uint64
	Status   string
	Query    string
}

type Repository interface {
	ListRecordings(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter ListFilter) ([]recordingentity.Recording, pagination.Meta, error)
	CreateRecording(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, recordingType recordingentity.RecordingType, start, end time.Time, durationSeconds uint32, filePath string) (recordingentity.Recording, error)
	GetRecording(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64) (recordingentity.Recording, error)
	UpdateRecordingStatus(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64, status, statusMessage, sourceFrameRate string) error
	SetReplacementRecording(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64, replacementRecordingID uint64) error
	SetRootRecording(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64, rootRecordingID uint64) error
}
