package evidence_artifact

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifactentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type CreateParams struct {
	Kind              string
	AssetKind         string
	AssetID           uint64
	DvrID             uint64
	CameraID          uint64
	UserID            uint64
	Status            string
	StatusMessage     string
	FileName          string
	FilePath          string
	ContentType       string
	FileSize          uint64
	SnapshotAtSeconds float64
	ClipStartSeconds  float64
	ClipEndSeconds    float64
}

type ListFilter struct {
	Kind      string
	AssetKind string
	DvrID     uint64
	CameraID  uint64
	UserID    uint64
	Status    string
	Query     string
}

type Repository interface {
	ListEvidenceArtifacts(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter, p pagination.Pagination) ([]evidenceartifactentity.EvidenceArtifact, pagination.Meta, error)
	GetEvidenceArtifact(ctx context.Context, rctx requestcontext.RequestContext, kind string, id uint64) (evidenceartifactentity.EvidenceArtifact, error)
	CreateEvidenceArtifact(ctx context.Context, rctx requestcontext.RequestContext, params CreateParams) (evidenceartifactentity.EvidenceArtifact, error)
}
