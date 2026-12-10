package condominium

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	condominiumentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/condominium"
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

type condominiumCreateRequestDTO struct {
	Name    string  `json:"name" valid:"required,stringlength(1|100)"`
	Address *string `json:"address,omitempty" valid:"optional,stringlength(0|255)"`
	Status  string  `json:"status,omitempty" valid:"optional,in(active|inactive)"`
}

func (r *condominiumCreateRequestDTO) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
	if r.Address != nil {
		*r.Address = strings.TrimSpace(*r.Address)
	}
}

func (h Handler) GetV1DatabaseCondominiums(c *gin.Context, params openapi.GetV1DatabaseCondominiumsParams) {
	h.ctx.ServeAuthJSON(c, "db.condominiums.list", "condominiums.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var order *string
		if params.Order != nil {
			value := strings.TrimSpace(string(*params.Order))
			order = &value
		}
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, params.Sort, order, params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		status := condominiumentity.StatusUnspecified
		if params.Status != nil {
			status = condominiumentity.Status(strings.TrimSpace(string(*params.Status)))
		}

		items, meta, err := h.ctx.Deps.CatalogUC.ListCondominiums(r.Context(), middleware.RequestContext(r), p, status)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.Condominium, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPICondominium(item))
		}

		return http.StatusOK, openapi.CondominiumListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1DatabaseCondominiums(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.condominiums.create", "condominiums.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.condominiums.create", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req condominiumCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			req.Normalize()
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			item := condominiumentity.Condominium{
				Name: req.Name,
			}
			if req.Address != nil {
				item.Address = *req.Address
			}
			if req.Status != "" {
				item.Status = condominiumentity.Status(req.Status)
			}

			created, err := h.ctx.Deps.CatalogUC.CreateCondominium(r.Context(), middleware.RequestContext(r), item)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusCreated, openapi.CondominiumResponse{Data: toOpenAPICondominium(created)}, nil
		}),
	)
}

func (h Handler) GetV1DatabaseCondominiumsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "db.condominiums.get", "condominiums.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
		}{ID: id}); httpErr != nil {
			return 0, nil, httpErr
		}

		item, err := h.ctx.Deps.CatalogUC.GetCondominium(r.Context(), middleware.RequestContext(r), uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.CondominiumResponse{Data: toOpenAPICondominium(item)}, nil
	})
}

func (h Handler) PatchV1DatabaseCondominiumsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.condominiums.update", "condominiums.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.condominiums.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.CondominiumUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			var patch condominiumentity.Patch
			if req.Name != nil {
				value := strings.TrimSpace(*req.Name)
				if httpErr := shared.ValidateStruct(struct {
					Name string `json:"name" valid:"required,stringlength(1|100)"`
				}{Name: value}); httpErr != nil {
					return 0, nil, httpErr
				}
				patch.Name = &value
			}
			if req.Address != nil {
				value := strings.TrimSpace(*req.Address)
				if httpErr := shared.ValidateStruct(struct {
					Address string `json:"address" valid:"stringlength(0|255)"`
				}{Address: value}); httpErr != nil {
					return 0, nil, httpErr
				}
				patch.Address = &value
			}
			if req.Status != nil {
				value := condominiumentity.Status(strings.ToLower(strings.TrimSpace(string(*req.Status))))
				if httpErr := shared.ValidateStruct(struct {
					Status string `json:"status" valid:"required~must be one of active or inactive,in(active|inactive)"`
				}{Status: string(value)}); httpErr != nil {
					return 0, nil, httpErr
				}
				patch.Status = &value
			}

			updated, err := h.ctx.Deps.CatalogUC.UpdateCondominium(r.Context(), middleware.RequestContext(r), uint64(id), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.CondominiumResponse{Data: toOpenAPICondominium(updated)}, nil
		}),
	)
}

func (h Handler) DeleteV1DatabaseCondominiumsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "gateway.condominiums.delete", "condominiums.delete",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.condominiums.delete", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}

			_, err := h.ctx.Deps.CatalogUC.DeleteCondominium(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}
