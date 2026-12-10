package permission

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/permission"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

type permissionCreateRequestDTO struct {
	Permission  string  `json:"permission" valid:"required,stringlength(1|100)"`
	Description *string `json:"description,omitempty" valid:"optional,stringlength(0|255)"`
	Status      string  `json:"status,omitempty" valid:"optional,in(active|inactive)"`
}

func (r *permissionCreateRequestDTO) Normalize() {
	r.Permission = strings.TrimSpace(r.Permission)
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
	if r.Description != nil {
		*r.Description = strings.TrimSpace(*r.Description)
	}
}

func (h Handler) GetV1DatabasePermissions(c *gin.Context, params openapi.GetV1DatabasePermissionsParams) {
	h.ctx.ServeAuthJSON(c, "db.permissions.list", "access_control.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var order *string
		if params.Order != nil {
			o := strings.TrimSpace(string(*params.Order))
			order = &o
		}
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, params.Sort, order, params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		stRaw := ""
		if params.Status != nil {
			stRaw = strings.TrimSpace(string(*params.Status))
		}
		if httpErr := shared.ValidateStruct(struct {
			Status string `json:"status" valid:"optional,in(active|inactive)"`
		}{Status: stRaw}); httpErr != nil {
			return 0, nil, httpErr
		}
		stFilter := status.EntityStatusUnspecified
		if stRaw != "" {
			stFilter = status.EntityStatus(stRaw)
		}

		items, meta, err := h.ctx.Deps.IamUC.ListPermissions(r.Context(), middleware.RequestContext(r), p, stFilter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.Permission, 0, len(items))
		for _, it := range items {
			out = append(out, toOpenAPIPermission(it))
		}

		return http.StatusOK, openapi.PermissionListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1DatabasePermissions(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.permissions.create", "access_control.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.permissions.create", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req permissionCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			in := permission.Permission{
				Permission: req.Permission,
				Status:     status.EntityStatus(req.Status),
			}
			if req.Description != nil {
				in.Description = *req.Description
			}
			if strings.TrimSpace(string(in.Status)) == "" {
				in.Status = status.EntityStatusActive
			}

			p, err := h.ctx.Deps.IamUC.CreatePermission(r.Context(), middleware.RequestContext(r), in)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusCreated, openapi.PermissionResponse{Data: toOpenAPIPermission(p)}, nil
		}),
	)
}

func (h Handler) DeleteV1DatabasePermissionsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.permissions.delete", "access_control.delete",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.permissions.delete", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}
			_, err := h.ctx.Deps.IamUC.DeletePermission(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}

func (h Handler) GetV1DatabasePermissionsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "db.permissions.get", "access_control.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
		}{ID: id}); httpErr != nil {
			return 0, nil, httpErr
		}
		p, err := h.ctx.Deps.IamUC.GetPermission(r.Context(), middleware.RequestContext(r), uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.PermissionResponse{Data: toOpenAPIPermission(p)}, nil
	})
}

func (h Handler) PatchV1DatabasePermissionsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.permissions.update", "access_control.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.permissions.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.PermissionUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			var permissionPtr *string
			if req.Permission != nil {
				s := strings.TrimSpace(*req.Permission)
				if httpErr := shared.ValidateStruct(struct {
					Permission string `json:"permission" valid:"required,stringlength(1|100)"`
				}{Permission: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				permissionPtr = &s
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

			var statusPtr *status.EntityStatus
			if req.Status != nil {
				stRaw := strings.ToLower(strings.TrimSpace(string(*req.Status)))
				if httpErr := shared.ValidateStruct(struct {
					Status string `json:"status" valid:"required~must be one of active or inactive,in(active|inactive)"`
				}{Status: stRaw}); httpErr != nil {
					return 0, nil, httpErr
				}
				st := status.EntityStatus(stRaw)
				statusPtr = &st
			}

			patch := permission.PermissionPatch{
				Permission:  permissionPtr,
				Description: descriptionPtr,
				Status:      statusPtr,
			}

			p, err := h.ctx.Deps.IamUC.UpdatePermission(r.Context(), middleware.RequestContext(r), uint64(id), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.PermissionResponse{Data: toOpenAPIPermission(p)}, nil
		}),
	)
}
