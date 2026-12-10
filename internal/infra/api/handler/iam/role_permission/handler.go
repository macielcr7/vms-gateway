package rolepermission

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role_permission"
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

type rolePermissionCreateRequestDTO struct {
	RoleID       int64  `json:"role_id" valid:"required~must be greater than 0,positive"`
	PermissionID int64  `json:"permission_id" valid:"required~must be greater than 0,positive"`
	GrantedBy    *int64 `json:"granted_by,omitempty"`
}

func (h Handler) GetV1DatabaseRolePermissions(c *gin.Context, params openapi.GetV1DatabaseRolePermissionsParams) {
	h.ctx.ServeAuthJSON(c, "db.role_permissions.list", "access_control.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var order *string
		if params.Order != nil {
			o := strings.TrimSpace(string(*params.Order))
			order = &o
		}
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, params.Sort, order, nil)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		var roleID uint64
		if params.RoleId != nil {
			if httpErr := shared.ValidateStruct(struct {
				RoleID int64 `json:"role_id" valid:"required~must be greater than 0,positive"`
			}{RoleID: *params.RoleId}); httpErr != nil {
				return 0, nil, httpErr
			}
			roleID = uint64(*params.RoleId)
		}
		var permissionID uint64
		if params.PermissionId != nil {
			if httpErr := shared.ValidateStruct(struct {
				PermissionID int64 `json:"permission_id" valid:"required~must be greater than 0,positive"`
			}{PermissionID: *params.PermissionId}); httpErr != nil {
				return 0, nil, httpErr
			}
			permissionID = uint64(*params.PermissionId)
		}

		items, meta, err := h.ctx.Deps.IamUC.ListRolePermissions(r.Context(), middleware.RequestContext(r), p, roleID, permissionID)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.RolePermission, 0, len(items))
		for _, it := range items {
			out = append(out, toOpenAPIRolePermission(it))
		}

		return http.StatusOK, openapi.RolePermissionListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1DatabaseRolePermissions(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.role_permissions.create", "access_control.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.role_permissions.create", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req rolePermissionCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			if req.GrantedBy != nil {
				if httpErr := shared.ValidateStruct(struct {
					GrantedBy int64 `json:"granted_by" valid:"required~must be greater than 0,positive"`
				}{GrantedBy: *req.GrantedBy}); httpErr != nil {
					return 0, nil, httpErr
				}
			}
			var grantedBy uint64
			if req.GrantedBy != nil {
				grantedBy = uint64(*req.GrantedBy)
			}

			rp, err := h.ctx.Deps.IamUC.CreateRolePermission(
				r.Context(),
				middleware.RequestContext(r),
				uint64(req.RoleID),
				uint64(req.PermissionID),
				grantedBy,
			)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusCreated, openapi.RolePermissionResponse{Data: toOpenAPIRolePermission(rp)}, nil
		}),
	)
}

func (h Handler) DeleteV1DatabaseRolePermissionsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.role_permissions.delete", "access_control.delete",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.role_permissions.delete", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}
			_, err := h.ctx.Deps.IamUC.DeleteRolePermission(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}

func (h Handler) GetV1DatabaseRolePermissionsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "db.role_permissions.get", "access_control.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
		}{ID: id}); httpErr != nil {
			return 0, nil, httpErr
		}
		rp, err := h.ctx.Deps.IamUC.GetRolePermission(r.Context(), middleware.RequestContext(r), uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.RolePermissionResponse{Data: toOpenAPIRolePermission(rp)}, nil
	})
}

func (h Handler) PatchV1DatabaseRolePermissionsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.role_permissions.update", "access_control.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.role_permissions.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.RolePermissionUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			patch := rolepermission.RolePermissionPatch{}
			if req.RoleId != nil {
				if httpErr := shared.ValidateStruct(struct {
					RoleID int64 `json:"role_id" valid:"required~must be greater than 0,positive"`
				}{RoleID: *req.RoleId}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint64(*req.RoleId)
				patch.RoleID = &v
			}
			if req.PermissionId != nil {
				if httpErr := shared.ValidateStruct(struct {
					PermissionID int64 `json:"permission_id" valid:"required~must be greater than 0,positive"`
				}{PermissionID: *req.PermissionId}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint64(*req.PermissionId)
				patch.PermissionID = &v
			}
			if req.GrantedBy != nil {
				if httpErr := shared.ValidateStruct(struct {
					GrantedBy int64 `json:"granted_by" valid:"required~must be greater than 0,positive"`
				}{GrantedBy: *req.GrantedBy}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint64(*req.GrantedBy)
				patch.GrantedBy = &v
			}

			rp, err := h.ctx.Deps.IamUC.UpdateRolePermission(r.Context(), middleware.RequestContext(r), uint64(id), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.RolePermissionResponse{Data: toOpenAPIRolePermission(rp)}, nil
		}),
	)
}
