package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifactentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
)

func (u Usecase) CreateEvidenceArtifact(ctx context.Context, rctx requestcontext.RequestContext, params evidenceartifactrepo.CreateParams) (evidenceartifactentity.EvidenceArtifact, error) {
	if u.EvidenceArtifacts == nil {
		return evidenceartifactentity.EvidenceArtifact{}, interfaces.ErrUnavailable
	}
	return u.EvidenceArtifacts.CreateEvidenceArtifact(ctx, rctx, params)
}
