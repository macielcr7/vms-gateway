package livewalllayouts

import (
	"net/http"

	"github.com/gin-gonic/gin"

	livewalllayoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_wall_layout"
	livewalllayoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_wall_layout"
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

func (h Handler) GetV1VmsLiveWallLayouts(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.live_wall_layouts.list", "live_wall.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		items, err := h.ctx.Deps.VmsUC.ListLiveWallLayouts(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.LiveWallLayout, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPI(item))
		}
		return http.StatusOK, openapi.LiveWallLayoutListResponse{Items: out}, nil
	})
}

func (h Handler) PostV1VmsLiveWallLayouts(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.live_wall_layouts.create", "live_wall.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.live_wall_layouts.create", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req openapi.LiveWallLayoutUpsertRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := validateUpsertRequest(req); httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.VmsUC.CreateLiveWallLayout(r.Context(), middleware.RequestContext(r), livewalllayoutrepo.CreateParams{
				Name:           req.Name,
				DvrID:          uint64(req.DvrId),
				GridPreset:     string(req.GridPreset),
				CameraIDs:      toUint64Slice(req.CameraIds),
				SharedWithRole: boolValue(req.SharedWithRole),
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusCreated, openapi.LiveWallLayoutResponse{Data: toOpenAPI(item)}, nil
		}),
	)
}

func (h Handler) PatchV1VmsLiveWallLayoutsLayoutId(c *gin.Context, layoutId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.live_wall_layouts.update", "live_wall.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			LayoutID int64 `json:"layout_id" valid:"required~must be greater than 0,positive"`
		}{LayoutID: layoutId}); httpErr != nil {
			return 0, nil, httpErr
		}

		var req openapi.LiveWallLayoutUpsertRequest
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := validateUpsertRequest(req); httpErr != nil {
			return 0, nil, httpErr
		}

		item, err := h.ctx.Deps.VmsUC.UpdateLiveWallLayout(r.Context(), middleware.RequestContext(r), uint64(layoutId), livewalllayoutrepo.UpdateParams{
			Name:           req.Name,
			DvrID:          uint64(req.DvrId),
			GridPreset:     string(req.GridPreset),
			CameraIDs:      toUint64Slice(req.CameraIds),
			SharedWithRole: boolValue(req.SharedWithRole),
		})
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.LiveWallLayoutResponse{Data: toOpenAPI(item)}, nil
	})
}

func (h Handler) DeleteV1VmsLiveWallLayoutsLayoutId(c *gin.Context, layoutId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.live_wall_layouts.delete", "live_wall.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			LayoutID int64 `json:"layout_id" valid:"required~must be greater than 0,positive"`
		}{LayoutID: layoutId}); httpErr != nil {
			return 0, nil, httpErr
		}

		deleted, err := h.ctx.Deps.VmsUC.DeleteLiveWallLayout(r.Context(), middleware.RequestContext(r), uint64(layoutId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		if !deleted {
			return 0, nil, &middleware.HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
		}
		return http.StatusNoContent, nil, nil
	})
}

func validateUpsertRequest(req openapi.LiveWallLayoutUpsertRequest) *middleware.HTTPError {
	if httpErr := shared.ValidateStruct(struct {
		Name       string `json:"name" valid:"required~name is required"`
		DvrID      int64  `json:"dvr_id" valid:"required~must be greater than 0,positive"`
		GridPreset string `json:"grid_preset" valid:"required~grid_preset is required,in(auto|1x1|2x2|3x3|4x4)"`
	}{Name: req.Name, DvrID: req.DvrId, GridPreset: string(req.GridPreset)}); httpErr != nil {
		return httpErr
	}
	if len(req.CameraIds) == 0 {
		return &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "camera_ids is required"}
	}
	for _, cameraID := range req.CameraIds {
		if cameraID <= 0 {
			return &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "camera_ids must contain positive ids"}
		}
	}
	return nil
}

func toOpenAPI(item livewalllayoutentity.LiveWallLayout) openapi.LiveWallLayout {
	out := openapi.LiveWallLayout{
		Id:             int64(item.ID),
		Name:           item.Name,
		OwnerUserId:    int64(item.OwnerUserID),
		DvrId:          int64(item.DvrID),
		GridPreset:     openapi.LiveWallLayoutGridPreset(item.GridPreset),
		CameraIds:      toInt64Slice(item.CameraIDs),
		SharedWithRole: item.SharedWithRole,
		CreatedAt:      item.CreatedAt,
		UpdatedAt:      item.UpdatedAt,
	}
	if item.SharedRoleID != 0 {
		value := int64(item.SharedRoleID)
		out.SharedRoleId = &value
	}
	return out
}

func toUint64Slice(items []int64) []uint64 {
	out := make([]uint64, 0, len(items))
	for _, item := range items {
		if item > 0 {
			out = append(out, uint64(item))
		}
	}
	return out
}

func toInt64Slice(items []uint64) []int64 {
	out := make([]int64, 0, len(items))
	for _, item := range items {
		out = append(out, int64(item))
	}
	return out
}

func boolValue(value *bool) bool {
	return value != nil && *value
}
