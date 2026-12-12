package camera

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	bulkoperationjobsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/bulk_operation_jobs"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

type cameraCreateRequestDTO struct {
	DvrID                   int64   `json:"dvr_id" valid:"required~must be greater than 0,positive"`
	Channel                 *int    `json:"channel,omitempty"`
	Name                    string  `json:"name" valid:"required,stringlength(1|100)"`
	Description             *string `json:"description,omitempty" valid:"optional,stringlength(0|255)"`
	Model                   *string `json:"model,omitempty" valid:"optional,stringlength(0|100)"`
	StreamType              string  `json:"stream_type,omitempty" valid:"optional,in(main|sub)"`
	Status                  string  `json:"status,omitempty" valid:"optional,in(active|inactive|error|offline)"`
	RecordingEnabled        *bool   `json:"recording_enabled,omitempty"`
	StreamingEnabled        *bool   `json:"streaming_enabled,omitempty"`
	ContinuousStreamEnabled *bool   `json:"continuous_stream_enabled,omitempty"`
}

type cameraImportJobRequestDTO struct {
	SourceName *string                 `json:"source_name,omitempty"`
	Rows       []cameraImportJobRowDTO `json:"rows"`
}

type cameraImportJobRowDTO struct {
	RowNumber int64                       `json:"row_number"`
	Data      openapi.CameraCreateRequest `json:"data"`
}

func (r *cameraCreateRequestDTO) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.StreamType = strings.ToLower(strings.TrimSpace(r.StreamType))
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))

	if r.Description != nil {
		*r.Description = strings.TrimSpace(*r.Description)
	}
	if r.Model != nil {
		*r.Model = strings.TrimSpace(*r.Model)
	}
}

func (h Handler) GetV1DatabaseCameras(c *gin.Context, params openapi.GetV1DatabaseCamerasParams) {
	h.ctx.ServeAuthJSON(c, "db.cameras.list", "cameras.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var order *string
		if params.Order != nil {
			o := strings.TrimSpace(string(*params.Order))
			order = &o
		}
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, params.Sort, order, params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		var dvrID uint64
		if params.DvrId != nil {
			if httpErr := shared.ValidateStruct(struct {
				DvrID int64 `json:"dvr_id" valid:"required~must be greater than 0,positive"`
			}{DvrID: *params.DvrId}); httpErr != nil {
				return 0, nil, httpErr
			}
			dvrID = uint64(*params.DvrId)
		}

		st := ""
		if params.Status != nil {
			st = strings.TrimSpace(string(*params.Status))
		}
		if httpErr := shared.ValidateStruct(struct {
			Status string `json:"status" valid:"optional,in(active|inactive|error|offline)"`
		}{Status: st}); httpErr != nil {
			return 0, nil, httpErr
		}
		status := camera.CameraStatusUnspecified
		if st != "" {
			status = camera.CameraStatus(st)
		}

		var channel uint32
		if params.Channel != nil {
			if httpErr := shared.ValidateStruct(struct {
				Channel int `json:"channel" valid:"range(0|2147483647)"`
			}{Channel: *params.Channel}); httpErr != nil {
				return 0, nil, httpErr
			}
			channel = uint32(*params.Channel)
		}

		items, meta, err := h.ctx.Deps.CatalogUC.ListCameras(r.Context(), middleware.RequestContext(r), p, dvrID, status, channel)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.Camera, 0, len(items))
		includeDvrNames := len(items) > 0 && h.ctx.HasOptionalPermission(r, "dvrs.read")
		for _, it := range items {
			mapped := toOpenAPICamera(it)
			if includeDvrNames {
				mapped.DvrName = shared.StringPtrIfNonEmpty(it.DvrName)
			}
			out = append(out, mapped)
		}

		return http.StatusOK, openapi.CameraListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1DatabaseCameras(c *gin.Context) {
	created := shared.ReplayCreatedResource(h.ctx.Deps.CatalogUC.GetCamera)
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		var req cameraCreateRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		if httpErr := shared.CheckReplayResource(r, uint64(req.DvrID), h.ctx.Deps.CatalogUC.GetDvr); httpErr != nil {
			return httpErr
		}
		return created.AuthorizeReplay(r, body)
	}}
	h.ctx.ServeAuthJSON(c, "gateway.cameras.create", "cameras.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.cameras.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req cameraCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			if req.Channel != nil {
				if httpErr := shared.ValidateStruct(struct {
					Channel int `json:"channel" valid:"range(0|2147483647)"`
				}{Channel: *req.Channel}); httpErr != nil {
					return 0, nil, httpErr
				}
			}

			in := camera.Camera{
				DvrID: uint64(req.DvrID),
				Name:  req.Name,
			}
			if req.Channel != nil {
				in.Channel = uint32(*req.Channel)
			}
			if req.Description != nil {
				in.Description = *req.Description
			}
			if req.Model != nil {
				in.Model = *req.Model
			}
			switch req.StreamType {
			case "", "main":
				in.StreamType = camera.StreamTypeMain
			case "sub":
				in.StreamType = camera.StreamTypeSub
			default:
				in.StreamType = camera.StreamTypeUnspecified
			}
			if req.Status != "" {
				in.Status = camera.CameraStatus(req.Status)
			}
			if strings.TrimSpace(string(in.Status)) == "" {
				in.Status = camera.CameraStatusActive
			}

			in.RecordingEnabled = true
			if req.RecordingEnabled != nil {
				in.RecordingEnabled = *req.RecordingEnabled
			}
			in.StreamingEnabled = true
			if req.StreamingEnabled != nil {
				in.StreamingEnabled = *req.StreamingEnabled
			}
			if req.ContinuousStreamEnabled != nil {
				in.ContinuousStreamEnabled = *req.ContinuousStreamEnabled
			}

			cam, err := h.ctx.Deps.CatalogUC.CreateCamera(r.Context(), middleware.RequestContext(r), in)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusCreated, openapi.CameraResponse{Data: toOpenAPICamera(cam)}, nil
		}),
	)
}

func (h Handler) PostV1DatabaseCamerasImportJobs(c *gin.Context) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		var req cameraImportJobRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		dvrs := make(map[int64]struct{}, len(req.Rows))
		for _, row := range req.Rows {
			dvrs[row.Data.DvrId] = struct{}{}
		}
		for id := range dvrs {
			if httpErr := shared.CheckReplayResource(r, uint64(id), h.ctx.Deps.CatalogUC.GetDvr); httpErr != nil {
				return httpErr
			}
		}
		return nil
	}}
	h.ctx.ServeAuthJSON(c, "gateway.cameras.import_jobs.create", "cameras.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.cameras.import_jobs.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req cameraImportJobRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if len(req.Rows) == 0 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "rows is required"}
			}

			rows := make([]vmsops.CameraImportJobRowParams, 0, len(req.Rows))
			for _, row := range req.Rows {
				if httpErr := shared.ValidateStruct(struct {
					RowNumber int64 `json:"row_number" valid:"required~must be greater than 0,positive"`
				}{RowNumber: row.RowNumber}); httpErr != nil {
					return 0, nil, httpErr
				}

				input, httpErr := toCameraImportJobRowParams(row.Data)
				if httpErr != nil {
					return 0, nil, httpErr
				}
				rows = append(rows, vmsops.CameraImportJobRowParams{
					RowNumber: uint64(row.RowNumber),
					Camera:    input,
				})
			}

			sourceName := ""
			if req.SourceName != nil {
				sourceName = strings.TrimSpace(*req.SourceName)
			}

			job, err := h.ctx.Deps.VmsUC.RunCameraImportJob(r.Context(), middleware.RequestContext(r), vmsops.CameraImportJobParams{
				SourceName: sourceName,
				Rows:       rows,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.BulkOperationJobResponse{Data: bulkoperationjobsh.ToOpenAPIBulkOperationJob(job)}, nil
		}),
	)
}

func (h Handler) DeleteV1DatabaseCamerasId(c *gin.Context, id int64) {
	policy := shared.ReplayDeletedResource(id, h.ctx.Deps.CatalogUC.GetCamera)
	h.ctx.ServeAuthJSON(c, "gateway.cameras.delete", "cameras.delete",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.cameras.delete", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}
			_, err := h.ctx.Deps.CatalogUC.DeleteCamera(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}

func (h Handler) GetV1DatabaseCamerasId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "db.cameras.get", "cameras.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
		}{ID: id}); httpErr != nil {
			return 0, nil, httpErr
		}
		cam, err := h.ctx.Deps.CatalogUC.GetCamera(r.Context(), middleware.RequestContext(r), uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.CameraResponse{Data: toOpenAPICamera(cam)}, nil
	})
}

func (h Handler) PatchV1DatabaseCamerasId(c *gin.Context, id int64) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		if httpErr := shared.CheckReplayResource(r, uint64(id), h.ctx.Deps.CatalogUC.GetCamera); httpErr != nil {
			return httpErr
		}
		var req openapi.CameraUpdateRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		if req.DvrId != nil {
			return shared.CheckReplayResource(r, uint64(*req.DvrId), h.ctx.Deps.CatalogUC.GetDvr)
		}
		return nil
	}}
	h.ctx.ServeAuthJSON(c, "gateway.cameras.update", "cameras.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.cameras.update", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.CameraUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			var namePtr *string
			if req.Name != nil {
				s := strings.TrimSpace(*req.Name)
				if httpErr := shared.ValidateStruct(struct {
					Name string `json:"name" valid:"required,stringlength(1|100)"`
				}{Name: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				namePtr = &s
			}

			var descriptionPtr *string
			if req.Description != nil {
				s := strings.TrimSpace(*req.Description)
				if httpErr := shared.ValidateStruct(struct {
					Description string `json:"description" valid:"stringlength(0|255)"`
				}{Description: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				descriptionPtr = &s
			}

			var modelPtr *string
			if req.Model != nil {
				s := strings.TrimSpace(*req.Model)
				if httpErr := shared.ValidateStruct(struct {
					Model string `json:"model" valid:"stringlength(0|100)"`
				}{Model: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				modelPtr = &s
			}

			patch := camera.CameraPatch{
				Name:                    namePtr,
				Description:             descriptionPtr,
				Model:                   modelPtr,
				RecordingEnabled:        req.RecordingEnabled,
				StreamingEnabled:        req.StreamingEnabled,
				ContinuousStreamEnabled: req.ContinuousStreamEnabled,
			}

			if req.DvrId != nil {
				if httpErr := shared.ValidateStruct(struct {
					DvrID int64 `json:"dvr_id" valid:"required~must be greater than 0,positive"`
				}{DvrID: *req.DvrId}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint64(*req.DvrId)
				patch.DvrID = &v
			}
			if req.Channel != nil {
				if httpErr := shared.ValidateStruct(struct {
					Channel int `json:"channel" valid:"range(0|2147483647)"`
				}{Channel: *req.Channel}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint32(*req.Channel)
				patch.Channel = &v
			}
			if req.StreamType != nil {
				stRaw := strings.ToLower(strings.TrimSpace(string(*req.StreamType)))
				if httpErr := shared.ValidateStruct(struct {
					StreamType string `json:"stream_type" valid:"required~must be one of main or sub,in(main|sub)"`
				}{StreamType: stRaw}); httpErr != nil {
					return 0, nil, httpErr
				}
				st := camera.StreamTypeUnspecified
				switch stRaw {
				case "main":
					st = camera.StreamTypeMain
				case "sub":
					st = camera.StreamTypeSub
				}
				patch.StreamType = &st
			}
			if req.Status != nil {
				stRaw := strings.ToLower(strings.TrimSpace(string(*req.Status)))
				if httpErr := shared.ValidateStruct(struct {
					Status string `json:"status" valid:"required~must be one of active/inactive/error/offline,in(active|inactive|error|offline)"`
				}{Status: stRaw}); httpErr != nil {
					return 0, nil, httpErr
				}
				st := camera.CameraStatus(stRaw)
				patch.Status = &st
			}

			cam, err := h.ctx.Deps.CatalogUC.UpdateCamera(r.Context(), middleware.RequestContext(r), uint64(id), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.CameraResponse{Data: toOpenAPICamera(cam)}, nil
		}),
	)
}

func toCameraImportJobRowParams(req openapi.CameraCreateRequest) (camera.Camera, *middleware.HTTPError) {
	if httpErr := shared.ValidateStruct(struct {
		DvrID int64  `json:"dvr_id" valid:"required~must be greater than 0,positive"`
		Name  string `json:"name" valid:"required,stringlength(1|100)"`
	}{
		DvrID: req.DvrId,
		Name:  strings.TrimSpace(req.Name),
	}); httpErr != nil {
		return camera.Camera{}, httpErr
	}
	if req.Channel != nil {
		if httpErr := shared.ValidateStruct(struct {
			Channel int `json:"channel" valid:"range(0|2147483647)"`
		}{Channel: *req.Channel}); httpErr != nil {
			return camera.Camera{}, httpErr
		}
	}

	input := camera.Camera{
		DvrID: uint64(req.DvrId),
		Name:  strings.TrimSpace(req.Name),
	}
	if req.Channel != nil {
		input.Channel = uint32(*req.Channel)
	}
	if req.Description != nil {
		input.Description = strings.TrimSpace(*req.Description)
	}
	if req.Model != nil {
		input.Model = strings.TrimSpace(*req.Model)
	}
	switch streamType := strings.ToLower(strings.TrimSpace(stringValue(req.StreamType))); streamType {
	case "", "main":
		input.StreamType = camera.StreamTypeMain
	case "sub":
		input.StreamType = camera.StreamTypeSub
	default:
		input.StreamType = camera.StreamTypeUnspecified
	}
	if status := strings.ToLower(strings.TrimSpace(stringValue(req.Status))); status != "" {
		input.Status = camera.CameraStatus(status)
	}
	if strings.TrimSpace(string(input.Status)) == "" {
		input.Status = camera.CameraStatusActive
	}

	input.RecordingEnabled = true
	if req.RecordingEnabled != nil {
		input.RecordingEnabled = *req.RecordingEnabled
	}
	input.StreamingEnabled = true
	if req.StreamingEnabled != nil {
		input.StreamingEnabled = *req.StreamingEnabled
	}
	if req.ContinuousStreamEnabled != nil {
		input.ContinuousStreamEnabled = *req.ContinuousStreamEnabled
	}

	return input, nil
}

func stringValue[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	return string(*value)
}
