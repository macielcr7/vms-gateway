package shared

import (
	"errors"
	"net/http"

	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

// MediaEvidenceStorage returns the storage configuration used by generation and downloads.
func (ctx *Context) MediaEvidenceStorage() vmsshared.MediaEvidenceStorageConfig {
	return vmsshared.MediaEvidenceStorageConfig{
		StorageDriver: ctx.Cfg.PlaybackStorageDriver(),
		BasePath:      ctx.Cfg.MediaBasePath,
		Store:         ctx.Deps.MediaEvidenceStore,
	}
}

// ServeGeneratedEvidence admits, publishes and streams one authenticated media request.
func (ctx *Context) ServeGeneratedEvidence(w http.ResponseWriter, r *http.Request, sourcePath string,
	params evidenceartifactrepo.CreateParams, generate func(*vmsshared.MediaGeneration) (vmsshared.GeneratedMediaFile, error),
) {
	job, err := ctx.Deps.MediaGenerator.Begin(r.Context(), sourcePath)
	if err != nil {
		vmsshared.WriteMediaGenerationError(w, err)
		return
	}
	defer job.Close()
	file, err := generate(job)
	if err != nil {
		vmsshared.WriteMediaGenerationError(w, err)
		return
	}
	rctx := middleware.RequestContext(r)
	params.UserID = rctx.UserID
	params.Status = "completed"
	if err := job.PublishEvidence(ctx.MediaEvidenceStorage(), rctx, params, file, ctx.Deps.VmsUC.CreateEvidenceArtifact); err != nil {
		vmsshared.WriteMediaGenerationError(w, err)
		return
	}
	if err := job.WriteDownload(w, file); err != nil {
		if errors.Is(err, http.ErrAbortHandler) {
			panic(http.ErrAbortHandler)
		}
		vmsshared.WriteMediaGenerationError(w, err)
	}
}
