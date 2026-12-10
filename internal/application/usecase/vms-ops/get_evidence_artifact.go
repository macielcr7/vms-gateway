package vmsops

import (
	"context"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifactentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
)

func (u Usecase) GetEvidenceArtifact(ctx context.Context, rctx requestcontext.RequestContext, kind string, id uint64) (evidenceartifactentity.EvidenceArtifact, error) {
	if u.EvidenceArtifacts == nil {
		return evidenceartifactentity.EvidenceArtifact{}, interfaces.ErrUnavailable
	}
	return u.EvidenceArtifacts.GetEvidenceArtifact(ctx, rctx, strings.ToLower(strings.TrimSpace(kind)), id)
}
