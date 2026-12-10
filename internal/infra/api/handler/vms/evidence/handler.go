package evidence

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	evidenceartifactentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1VmsEvidence(c *gin.Context, params openapi.GetV1VmsEvidenceParams) {
	h.ctx.ServeAuthJSON(c, "gateway.evidence.list", "evidence.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, stringEnumPtr(params.Sort), stringEnumPtr(params.Order), params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		items, meta, err := h.ctx.Deps.VmsUC.ListEvidenceArtifacts(r.Context(), middleware.RequestContext(r), evidenceartifactrepo.ListFilter{
			Kind:      stringValue(params.Kind),
			AssetKind: stringValue(params.AssetKind),
			DvrID:     uint64Value(params.DvrId),
			CameraID:  uint64Value(params.CameraId),
			UserID:    uint64Value(params.UserId),
			Status:    stringValue(params.Status),
			Query:     stringValue(params.Q),
		}, p)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.EvidenceArtifact, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPI(item))
		}

		return http.StatusOK, openapi.EvidenceArtifactListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) GetV1VmsEvidenceKindId(c *gin.Context, kind string, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.evidence.get", "evidence.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if id <= 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "id must be greater than 0"}
		}

		item, err := h.ctx.Deps.VmsUC.GetEvidenceArtifact(r.Context(), middleware.RequestContext(r), kind, uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.EvidenceArtifactResponse{
			Data: toOpenAPI(item),
		}, nil
	})
}

func (h Handler) GetV1VmsEvidenceKindIdDownload(c *gin.Context, kind string, id int64) {
	h.ctx.Mw.WrapAuth("gateway.evidence.download", "evidence.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id <= 0 {
			middleware.WriteError(w, http.StatusBadRequest, "bad_request", "id must be greater than 0", nil)
			return
		}

		item, err := h.ctx.Deps.VmsUC.GetEvidenceArtifact(r.Context(), middleware.RequestContext(r), kind, uint64(id))
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		retention := h.ctx.Cfg.MediaEvidenceRetention
		if item.Status != "completed" || (retention > 0 && !item.CreatedAt.IsZero() && !time.Now().Before(item.CreatedAt.Add(retention))) {
			middleware.WriteError(w, http.StatusNotFound, "not_found", "evidence file not found", nil)
			return
		}

		h.ctx.Deps.MediaTransfers.Serve(middleware.MediaPlayback, w, r, func(w http.ResponseWriter, r *http.Request) {
			err := vmsshared.ServeStoredDownload(w, r, h.ctx.MediaEvidenceStorage(), item.FilePath, item.ContentType, item.FileName)
			if err == nil {
				return
			}
			if errors.Is(err, http.ErrAbortHandler) {
				panic(http.ErrAbortHandler)
			}
			switch err.Error() {
			case "playback_file_not_found":
				middleware.WriteError(w, http.StatusNotFound, "not_found", "evidence file not found", nil)
			case "playback_not_supported_for_storage_driver":
				middleware.WriteError(w, http.StatusServiceUnavailable, "unavailable", "evidence download not supported for storage driver", nil)
			default:
				middleware.WriteError(w, http.StatusInternalServerError, "internal_error", "failed to serve persisted evidence file", nil)
			}
		})
	})).ServeHTTP(c.Writer, c.Request)
}

func toOpenAPI(item evidenceartifactentity.EvidenceArtifact) openapi.EvidenceArtifact {
	out := openapi.EvidenceArtifact{
		Id:          int64(item.ID),
		Kind:        openapi.EvidenceArtifactKind(item.Kind),
		AssetKind:   openapi.EvidenceArtifactAssetKind(item.AssetKind),
		AssetId:     int64(item.AssetID),
		DvrId:       int64(item.DvrID),
		CameraId:    int64(item.CameraID),
		UserId:      int64(item.UserID),
		Status:      openapi.EvidenceArtifactStatus(item.Status),
		FileName:    item.FileName,
		FilePath:    item.FilePath,
		ContentType: item.ContentType,
		FileSize:    int64(item.FileSize),
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
	}
	if item.StatusMessage != "" {
		out.StatusMessage = &item.StatusMessage
	}
	if item.SnapshotAtSeconds > 0 || item.Kind == "snapshot" || item.Kind == "export" {
		value := item.SnapshotAtSeconds
		out.SnapshotAtSeconds = &value
	}
	if item.ClipEndSeconds > 0 || item.Kind == "clip" || item.Kind == "export" {
		start := item.ClipStartSeconds
		end := item.ClipEndSeconds
		out.ClipStartSeconds = &start
		out.ClipEndSeconds = &end
	}
	return out
}

func stringEnumPtr[T ~string](value *T) *string {
	if value == nil {
		return nil
	}
	normalized := string(*value)
	return &normalized
}

func stringValue[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	return string(*value)
}

func uint64Value(value *int64) uint64 {
	if value == nil || *value <= 0 {
		return 0
	}
	return uint64(*value)
}
