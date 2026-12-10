package role

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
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

type roleCreateRequestDTO struct {
	Name                string  `json:"name" valid:"required,stringlength(1|50)"`
	Description         *string `json:"description,omitempty" valid:"optional,stringlength(0|255)"`
	Status              string  `json:"status,omitempty" valid:"optional,in(active|inactive)"`
	DelegatedAssignable *bool   `json:"delegated_assignable,omitempty"`
}

func (r *roleCreateRequestDTO) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
	if r.Description != nil {
		*r.Description = strings.TrimSpace(*r.Description)
	}
}

func (h Handler) GetV1DatabaseRoles(c *gin.Context, params openapi.GetV1DatabaseRolesParams) {
	h.serveRoleCatalogJSON(c, "db.roles.list", func(r *http.Request) (int, any, *middleware.HTTPError) {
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

		items, meta, err := h.ctx.Deps.IamUC.ListRoles(r.Context(), middleware.RequestContext(r), p, stFilter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.Role, 0, len(items))
		for _, it := range items {
			out = append(out, toOpenAPIRole(it))
		}

		return http.StatusOK, openapi.RoleListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1DatabaseRoles(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.roles.create", "access_control.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.roles.create", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req roleCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			in := role.Role{
				Name:   req.Name,
				Status: status.EntityStatus(req.Status),
			}
			if req.Description != nil {
				in.Description = *req.Description
			}
			if req.DelegatedAssignable != nil {
				in.DelegatedAssignable = *req.DelegatedAssignable
			}
			if strings.TrimSpace(string(in.Status)) == "" {
				in.Status = status.EntityStatusActive
			}

			created, err := h.ctx.Deps.IamUC.CreateRole(r.Context(), middleware.RequestContext(r), in)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusCreated, openapi.RoleResponse{Data: toOpenAPIRole(created)}, nil
		}),
	)
}

func (h Handler) DeleteV1DatabaseRolesId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.roles.delete", "access_control.delete",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.roles.delete", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}
			_, err := h.ctx.Deps.IamUC.DeleteRole(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}

func (h Handler) GetV1DatabaseRolesId(c *gin.Context, id int64) {
	h.serveRoleCatalogJSON(c, "db.roles.get", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
		}{ID: id}); httpErr != nil {
			return 0, nil, httpErr
		}
		found, err := h.ctx.Deps.IamUC.GetRole(r.Context(), middleware.RequestContext(r), uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.RoleResponse{Data: toOpenAPIRole(found)}, nil
	})
}

func (h Handler) PatchV1DatabaseRolesId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.roles.update", "access_control.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.roles.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.RoleUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			var namePtr *string
			if req.Name != nil {
				s := strings.TrimSpace(*req.Name)
				if httpErr := shared.ValidateStruct(struct {
					Name string `json:"name" valid:"required,stringlength(1|50)"`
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

			var delegatedAssignablePtr *bool
			if req.DelegatedAssignable != nil {
				value := *req.DelegatedAssignable
				delegatedAssignablePtr = &value
			}

			patch := role.RolePatch{
				Name:                namePtr,
				Description:         descriptionPtr,
				Status:              statusPtr,
				DelegatedAssignable: delegatedAssignablePtr,
			}

			updated, err := h.ctx.Deps.IamUC.UpdateRole(r.Context(), middleware.RequestContext(r), uint64(id), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.RoleResponse{Data: toOpenAPIRole(updated)}, nil
		}),
	)
}

var roleCatalogPermissions = []string{
	"access_control.read",
	"users.read",
	"users.write",
	"service_accounts.read",
	"service_accounts.write",
	"sso.read",
	"sso.write",
}

func (h Handler) serveRoleCatalogJSON(c *gin.Context, routeName string, hfn middleware.JSONHandler) {
	h.ctx.ServeAuthJSON(c, routeName, "", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := h.ensureRoleCatalogReadable(r); httpErr != nil {
			return 0, nil, httpErr
		}
		return hfn(r)
	})
}

func (h Handler) ensureRoleCatalogReadable(r *http.Request) *middleware.HTTPError {
	if h.ctx.Deps.RBAC == nil {
		return middleware.MapError(interfaces.ErrUnavailable)
	}
	rctx := middleware.RequestContext(r)
	for _, permission := range roleCatalogPermissions {
		ok, err := h.ctx.Deps.RBAC.HasPermission(r.Context(), rctx, rctx.RoleID, permission, time.Now().UTC())
		if err != nil {
			return middleware.MapError(interfaces.ErrUnavailable)
		}
		if ok {
			return nil
		}
	}
	return middleware.MapError(interfaces.ErrForbidden)
}
