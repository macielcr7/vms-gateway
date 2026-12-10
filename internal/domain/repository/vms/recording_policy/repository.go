package recording_policy

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
)

type Repository interface {
	ListRecordingPolicies(ctx context.Context, rctx requestcontext.RequestContext) ([]recordingprofile.Profile, error)
	ReplaceRecordingPolicies(ctx context.Context, rctx requestcontext.RequestContext, items []recordingprofile.Profile) error
}
