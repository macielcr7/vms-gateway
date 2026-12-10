package user

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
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

type userCreateRequestDTO struct {
	Username            string  `json:"username" valid:"required,stringlength(1|50)"`
	Email               string  `json:"email" valid:"required,email,stringlength(1|100)"`
	Password            string  `json:"password" valid:"required"`
	FullName            string  `json:"full_name" valid:"required,stringlength(1|100)"`
	RoleID              int64   `json:"role_id" valid:"required~must be greater than 0,positive"`
	CondominiumID       *int64  `json:"condominium_id,omitempty"`
	Department          *string `json:"department,omitempty" valid:"optional,stringlength(0|100)"`
	Phone               *string `json:"phone,omitempty" valid:"optional,stringlength(0|20)"`
	AvatarURL           *string `json:"avatar_url,omitempty" valid:"optional,stringlength(0|255)"`
	Status              string  `json:"status,omitempty" valid:"optional,in(active|inactive)"`
	ForcePasswordChange *bool   `json:"force_password_change,omitempty"`
}

func (r *userCreateRequestDTO) Normalize() {
	r.Username = strings.TrimSpace(r.Username)
	r.Email = strings.TrimSpace(r.Email)
	r.FullName = strings.TrimSpace(r.FullName)
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))

	if r.Department != nil {
		*r.Department = strings.TrimSpace(*r.Department)
	}
	if r.Phone != nil {
		*r.Phone = strings.TrimSpace(*r.Phone)
	}
	if r.AvatarURL != nil {
		*r.AvatarURL = strings.TrimSpace(*r.AvatarURL)
	}
}

func (h Handler) GetV1DatabaseUsers(c *gin.Context, params openapi.GetV1DatabaseUsersParams) {
	h.ctx.ServeAuthJSON(c, "db.users.list", "users.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var order *string
		if params.Order != nil {
			o := strings.TrimSpace(string(*params.Order))
			order = &o
		}
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, params.Sort, order, params.Q)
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

		items, meta, err := h.ctx.Deps.IamUC.ListUsers(r.Context(), middleware.RequestContext(r), p, roleID, stFilter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.User, 0, len(items))
		for _, it := range items {
			out = append(out, toOpenAPIUser(it))
		}

		return http.StatusOK, openapi.UserListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1DatabaseUsers(c *gin.Context) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		var req userCreateRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		if err := h.ctx.Deps.IamUC.EnsureRoleAssignable(r.Context(), middleware.RequestContext(r), uint64(req.RoleID)); err != nil {
			return middleware.MapError(err)
		}
		id, httpErr := shared.CachedResourceID(body)
		if httpErr != nil {
			return httpErr
		}
		return shared.CheckReplayResource(r, id, h.ctx.Deps.IamUC.GetUser)
	}}
	h.ctx.ServeAuthJSON(c, "gateway.users.create", "users.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.users.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req userCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			req.Normalize()
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}
			if req.CondominiumID != nil {
				if httpErr := shared.ValidateStruct(struct {
					CondominiumID int64 `json:"condominium_id" valid:"required~must be greater than 0,positive"`
				}{CondominiumID: *req.CondominiumID}); httpErr != nil {
					return 0, nil, httpErr
				}
			}

			in := user.User{
				Username: req.Username,
				Email:    req.Email,
				FullName: req.FullName,
				RoleID:   uint64(req.RoleID),
				Status:   status.EntityStatus(req.Status),
			}
			if req.CondominiumID != nil {
				in.CondominiumID = uint64(*req.CondominiumID)
			}
			if req.Department != nil {
				in.Department = *req.Department
			}
			if req.Phone != nil {
				in.Phone = *req.Phone
			}
			if req.AvatarURL != nil {
				in.AvatarURL = *req.AvatarURL
			}
			if req.ForcePasswordChange != nil {
				in.ForcePasswordChange = *req.ForcePasswordChange
			}
			if strings.TrimSpace(string(in.Status)) == "" {
				in.Status = status.EntityStatusActive
			}

			created, err := h.ctx.Deps.IamUC.CreateUser(r.Context(), middleware.RequestContext(r), in, req.Password)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusCreated, openapi.UserResponse{Data: toOpenAPIUser(created)}, nil
		}),
	)
}

func (h Handler) DeleteV1DatabaseUsersId(c *gin.Context, id int64) {
	policy := shared.ReplayDeletedResource(id, h.ctx.Deps.IamUC.GetUser)
	h.ctx.ServeAuthJSON(c, "gateway.users.delete", "users.delete",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.users.delete", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}
			_, err := h.ctx.Deps.IamUC.DeleteUser(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}

func (h Handler) GetV1DatabaseUsersId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "db.users.get", "users.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
		}{ID: id}); httpErr != nil {
			return 0, nil, httpErr
		}
		found, err := h.ctx.Deps.IamUC.GetUser(r.Context(), middleware.RequestContext(r), uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.UserResponse{Data: toOpenAPIUser(found)}, nil
	})
}

func (h Handler) PatchV1DatabaseUsersId(c *gin.Context, id int64) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		if httpErr := shared.CheckReplayResource(r, uint64(id), h.ctx.Deps.IamUC.GetUser); httpErr != nil {
			return httpErr
		}
		var req openapi.UserUpdateRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		if req.RoleId != nil {
			return middleware.MapError(h.ctx.Deps.IamUC.EnsureRoleAssignable(r.Context(), middleware.RequestContext(r), uint64(*req.RoleId)))
		}
		return nil
	}}
	h.ctx.ServeAuthJSON(c, "gateway.users.update", "users.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.users.update", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.UserUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			var usernamePtr *string
			if req.Username != nil {
				s := strings.TrimSpace(*req.Username)
				if httpErr := shared.ValidateStruct(struct {
					Username string `json:"username" valid:"required,stringlength(1|50)"`
				}{Username: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				usernamePtr = &s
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

			var emailPtr *string
			if req.Email != nil {
				s := strings.TrimSpace(string(*req.Email))
				if httpErr := shared.ValidateStruct(struct {
					Email string `json:"email" valid:"required,email,stringlength(1|100)"`
				}{Email: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				emailPtr = &s
			}

			var passwordPtr *string
			if req.Password != nil {
				if httpErr := shared.ValidateStruct(struct {
					Password string `json:"password" valid:"required"`
				}{Password: *req.Password}); httpErr != nil {
					return 0, nil, httpErr
				}
				passwordPtr = req.Password
			}

			var fullNamePtr *string
			if req.FullName != nil {
				s := strings.TrimSpace(*req.FullName)
				if httpErr := shared.ValidateStruct(struct {
					FullName string `json:"full_name" valid:"required,stringlength(1|100)"`
				}{FullName: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				fullNamePtr = &s
			}

			var departmentPtr *string
			if req.Department != nil {
				s := strings.TrimSpace(*req.Department)
				if httpErr := shared.ValidateStruct(struct {
					Department string `json:"department" valid:"stringlength(0|100)"`
				}{Department: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				departmentPtr = &s
			}

			var phonePtr *string
			if req.Phone != nil {
				s := strings.TrimSpace(*req.Phone)
				if httpErr := shared.ValidateStruct(struct {
					Phone string `json:"phone" valid:"stringlength(0|20)"`
				}{Phone: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				phonePtr = &s
			}

			var avatarURLPtr *string
			if req.AvatarUrl != nil {
				s := strings.TrimSpace(*req.AvatarUrl)
				if httpErr := shared.ValidateStruct(struct {
					AvatarURL string `json:"avatar_url" valid:"stringlength(0|255)"`
				}{AvatarURL: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				avatarURLPtr = &s
			}

			patch := user.UserPatch{
				Username:            usernamePtr,
				Email:               emailPtr,
				Password:            passwordPtr,
				FullName:            fullNamePtr,
				Department:          departmentPtr,
				Phone:               phonePtr,
				AvatarURL:           avatarURLPtr,
				Status:              statusPtr,
				ForcePasswordChange: req.ForcePasswordChange,
			}

			if req.RoleId != nil {
				if httpErr := shared.ValidateStruct(struct {
					RoleID int64 `json:"role_id" valid:"required~must be greater than 0,positive"`
				}{RoleID: *req.RoleId}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint64(*req.RoleId)
				patch.RoleID = &v
			}
			if req.CondominiumId != nil {
				if httpErr := shared.ValidateStruct(struct {
					CondominiumID int64 `json:"condominium_id" valid:"required~must be greater than 0,positive"`
				}{CondominiumID: *req.CondominiumId}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint64(*req.CondominiumId)
				patch.CondominiumID = &v
			}

			updated, err := h.ctx.Deps.IamUC.UpdateUser(r.Context(), middleware.RequestContext(r), uint64(id), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.UserResponse{Data: toOpenAPIUser(updated)}, nil
		}),
	)
}
