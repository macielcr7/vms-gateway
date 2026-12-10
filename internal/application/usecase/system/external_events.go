package system

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	externalevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/external_event"
)

func (u Usecase) RecordExternalEvent(ctx context.Context, rctx requestcontext.RequestContext, input externalevententity.RecordInput) (externalevententity.ExternalEvent, error) {
	if u.ExternalEvents == nil {
		return externalevententity.ExternalEvent{}, interfaces.ErrUnavailable
	}
	input = input.Normalize()
	if !input.IsValid() {
		return externalevententity.ExternalEvent{}, interfaces.ErrInvalidArgument
	}
	return u.ExternalEvents.RecordExternalEvent(ctx, rctx, input)
}
