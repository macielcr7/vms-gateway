package service_account

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	serviceaccount "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/service_account"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

type serviceAccountCreateRequestDTO struct {
	Name        string  `json:"name" valid:"required,stringlength(1|100)"`
	Description *string `json:"description,omitempty" valid:"optional,stringlength(0|255)"`
	RoleID      int64   `json:"role_id" valid:"required~must be greater than 0,positive"`
	Status      string  `json:"status,omitempty" valid:"optional,in(active|inactive)"`
}

type serviceAccountUpdateRequestDTO struct {
	Name        *string `json:"name,omitempty" valid:"optional,stringlength(1|100)"`
	Description *string `json:"description,omitempty" valid:"optional,stringlength(0|255)"`
	RoleID      *int64  `json:"role_id,omitempty" valid:"optional~must be greater than 0,positive"`
	Status      *string `json:"status,omitempty" valid:"optional,in(active|inactive)"`
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (r *serviceAccountCreateRequestDTO) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
	if r.Description != nil {
		value := strings.TrimSpace(*r.Description)
		r.Description = &value
	}
}

func (r *serviceAccountUpdateRequestDTO) Normalize() {
	if r.Name != nil {
		value := strings.TrimSpace(*r.Name)
		r.Name = &value
	}
	if r.Description != nil {
		value := strings.TrimSpace(*r.Description)
		r.Description = &value
	}
	if r.Status != nil {
		value := strings.ToLower(strings.TrimSpace(*r.Status))
		r.Status = &value
	}
}

func (h Handler) GetV1DatabaseServiceAccounts(c *gin.Context, params openapi.GetV1DatabaseServiceAccountsParams) {
	h.ctx.ServeAuthJSON(c, "db.service_accounts.list", "service_accounts.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var order *string
		if params.Order != nil {
			value := strings.TrimSpace(string(*params.Order))
			order = &value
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

		st := iamstatus.EntityStatusUnspecified
		if params.Status != nil {
			st = iamstatus.EntityStatus(strings.TrimSpace(string(*params.Status)))
		}

		items, meta, err := h.ctx.Deps.IamUC.ListServiceAccounts(r.Context(), middleware.RequestContext(r), p, roleID, st)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.ServiceAccount, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIServiceAccount(item))
		}

		return http.StatusOK, openapi.ServiceAccountListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1DatabaseServiceAccounts(c *gin.Context) {
	policy := middleware.IdempotencyPolicy{
		OneTimeResponse:      true,
		TransactionalReceipt: true,
		AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
			var req serviceAccountCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return httpErr
			}
			return middleware.MapError(h.ctx.Deps.IamUC.EnsureRoleAssignable(r.Context(), middleware.RequestContext(r), uint64(req.RoleID)))
		},
	}
	h.ctx.ServeAuthJSON(c, "gateway.service_accounts.create", "service_accounts.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.service_accounts.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req serviceAccountCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			req.Normalize()
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			in := serviceaccount.ServiceAccount{
				Name:   req.Name,
				RoleID: uint64(req.RoleID),
				Status: iamstatus.EntityStatusActive,
			}
			if req.Description != nil {
				in.Description = *req.Description
			}
			if strings.TrimSpace(req.Status) != "" {
				in.Status = iamstatus.EntityStatus(req.Status)
			}

			created, clientSecret, err := h.ctx.Deps.IamUC.CreateServiceAccount(r.Context(), middleware.RequestContext(r), in)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusCreated, openapi.ServiceAccountSecretResponse{
				Data:         toOpenAPIServiceAccount(created),
				ClientSecret: clientSecret,
			}, nil
		}),
	)
}

func (h Handler) GetV1DatabaseServiceAccountsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "db.service_accounts.get", "service_accounts.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := validateServiceAccountID(id); httpErr != nil {
			return 0, nil, httpErr
		}
		item, err := h.ctx.Deps.IamUC.GetServiceAccount(r.Context(), middleware.RequestContext(r), uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.ServiceAccountResponse{Data: toOpenAPIServiceAccount(item)}, nil
	})
}

func (h Handler) PatchV1DatabaseServiceAccountsId(c *gin.Context, id int64) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		if httpErr := shared.CheckReplayResource(r, uint64(id), h.ctx.Deps.IamUC.GetServiceAccount); httpErr != nil {
			return httpErr
		}
		var req serviceAccountUpdateRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		if req.RoleID != nil {
			return middleware.MapError(h.ctx.Deps.IamUC.EnsureRoleAssignable(r.Context(), middleware.RequestContext(r), uint64(*req.RoleID)))
		}
		return nil
	}}
	h.ctx.ServeAuthJSON(c, "gateway.service_accounts.update", "service_accounts.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.service_accounts.update", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := validateServiceAccountID(id); httpErr != nil {
				return 0, nil, httpErr
			}

			var req serviceAccountUpdateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			req.Normalize()
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			patch := serviceaccount.Patch{}
			patch.Name = req.Name
			patch.Description = req.Description
			if req.RoleID != nil {
				value := uint64(*req.RoleID)
				patch.RoleID = &value
			}
			if req.Status != nil {
				value := iamstatus.EntityStatus(*req.Status)
				patch.Status = &value
			}

			item, err := h.ctx.Deps.IamUC.UpdateServiceAccount(r.Context(), middleware.RequestContext(r), uint64(id), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.ServiceAccountResponse{Data: toOpenAPIServiceAccount(item)}, nil
		}),
	)
}

func (h Handler) DeleteV1DatabaseServiceAccountsId(c *gin.Context, id int64) {
	policy := shared.ReplayDeletedResource(id, h.ctx.Deps.IamUC.GetServiceAccount)
	h.ctx.ServeAuthJSON(c, "gateway.service_accounts.delete", "service_accounts.delete",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.service_accounts.delete", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := validateServiceAccountID(id); httpErr != nil {
				return 0, nil, httpErr
			}
			_, err := h.ctx.Deps.IamUC.DeleteServiceAccount(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}

func (h Handler) PostV1DatabaseServiceAccountsIdRotateSecret(c *gin.Context, id int64) {
	policy := shared.ReplayResource(id, h.ctx.Deps.IamUC.GetServiceAccount)
	policy.OneTimeResponse = true
	policy.TransactionalReceipt = true
	h.ctx.ServeAuthJSON(c, "gateway.service_accounts.rotate_secret", "service_accounts.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.service_accounts.rotate_secret", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := validateServiceAccountID(id); httpErr != nil {
				return 0, nil, httpErr
			}
			item, clientSecret, err := h.ctx.Deps.IamUC.RotateServiceAccountSecret(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.ServiceAccountSecretResponse{
				Data:         toOpenAPIServiceAccount(item),
				ClientSecret: clientSecret,
			}, nil
		}),
	)
}

func validateServiceAccountID(id int64) *middleware.HTTPError {
	return shared.ValidateStruct(struct {
		ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
	}{ID: id})
}

func toOpenAPIServiceAccount(in serviceaccount.ServiceAccount) openapi.ServiceAccount {
	return openapi.ServiceAccount{
		Id:              int64(in.ID),
		ClientId:        in.ClientID,
		Name:            in.Name,
		Description:     shared.StringPtrIfNonEmpty(in.Description),
		RoleId:          int64(in.RoleID),
		Status:          openapi.ServiceAccountStatus(in.Status),
		HasClientSecret: in.HasClientSecret,
		LastUsedAt:      shared.TimePtrIfNonZero(in.LastUsedAt),
		CreatedAt:       shared.TimePtrIfNonZero(in.CreatedAt),
		UpdatedAt:       shared.TimePtrIfNonZero(in.UpdatedAt),
	}
}
