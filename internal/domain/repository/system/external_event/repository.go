package external_event

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	externalevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/external_event"
)

type Repository interface {
	RecordExternalEvent(ctx context.Context, rctx requestcontext.RequestContext, input externalevententity.RecordInput) (externalevententity.ExternalEvent, error)
}
