package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifactentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
)

func (u Usecase) ListEvidenceArtifacts(ctx context.Context, rctx requestcontext.RequestContext, filter evidenceartifactrepo.ListFilter, p pagination.Pagination) ([]evidenceartifactentity.EvidenceArtifact, pagination.Meta, error) {
	if u.EvidenceArtifacts == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.EvidenceArtifacts.ListEvidenceArtifacts(ctx, rctx, filter, p)
}
