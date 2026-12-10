package dashboardsummary

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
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

func (h Handler) GetV1SystemDashboardSummary(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.dashboard.summary", "dashboard.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		out, err := h.ctx.Deps.SystemUC.GetDashboardSummary(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.SystemDashboardSummaryResponse{
			Data: openapi.SystemDashboardSummary{
				DvrsTotal:    int64(out.DvrsTotal),
				CamerasTotal: int64(out.CamerasTotal),
				OpenAlerts:   int64(out.OpenAlerts),
				AuthEvents:   int64(out.AuthEvents),
				DvrsByStatus: openapi.SystemDeviceStatusCounts{
					Active:   int64(out.DvrsByStatus.Active),
					Inactive: int64(out.DvrsByStatus.Inactive),
					Error:    int64(out.DvrsByStatus.Error),
					Offline:  int64(out.DvrsByStatus.Offline),
				},
				CamerasByStatus: openapi.SystemDeviceStatusCounts{
					Active:   int64(out.CamerasByStatus.Active),
					Inactive: int64(out.CamerasByStatus.Inactive),
					Error:    int64(out.CamerasByStatus.Error),
					Offline:  int64(out.CamerasByStatus.Offline),
				},
			},
		}, nil
	})
}

func (h Handler) GetV1SystemFleetAttention(c *gin.Context, params openapi.GetV1SystemFleetAttentionParams) {
	h.ctx.ServeAuthJSON(c, "system.fleet_attention.list", "dashboard.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		limit := uint32(5)
		if params.Limit != nil {
			if httpErr := shared.ValidateStruct(struct {
				Limit int `json:"limit" valid:"required~must be greater than 0,positive"`
			}{Limit: *params.Limit}); httpErr != nil {
				return 0, nil, httpErr
			}
			limit = uint32(*params.Limit)
		}

		out, err := h.ctx.Deps.SystemUC.ListFleetAttention(r.Context(), middleware.RequestContext(r), limit)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		dvrs := make([]openapi.SystemFleetAttentionDvr, 0, len(out.Dvrs))
		for _, item := range out.Dvrs {
			dvrs = append(dvrs, openapi.SystemFleetAttentionDvr{
				Id:           int64(item.ID),
				Name:         item.Name,
				Status:       openapi.SystemFleetAttentionDvrStatus(item.Status),
				Manufacturer: item.Manufacturer,
				Model:        optionalStringPtr(item.Model),
				SerialNumber: optionalStringPtr(item.SerialNumber),
				LastAlert:    toOpenAPISystemAlertPtr(item.LastAlert),
			})
		}

		cameras := make([]openapi.SystemFleetAttentionCamera, 0, len(out.Cameras))
		for _, item := range out.Cameras {
			cameras = append(cameras, openapi.SystemFleetAttentionCamera{
				Id:        int64(item.ID),
				DvrId:     int64(item.DvrID),
				Channel:   optionalInt64Ptr(int64(item.Channel)),
				Name:      item.Name,
				Status:    openapi.SystemFleetAttentionCameraStatus(item.Status),
				Model:     optionalStringPtr(item.Model),
				LastAlert: toOpenAPISystemAlertPtr(item.LastAlert),
			})
		}

		return http.StatusOK, openapi.SystemFleetAttentionResponse{
			Data: openapi.SystemFleetAttention{
				Dvrs:    dvrs,
				Cameras: cameras,
			},
		}, nil
	})
}

func toOpenAPISystemAlertPtr(item *alertentity.Alert) *openapi.SystemAlert {
	if item == nil {
		return nil
	}
	out := openapi.SystemAlert{
		Id:           int64(item.ID),
		AlertType:    item.AlertType,
		Severity:     openapi.SystemAlertSeverity(item.Severity),
		Title:        item.Title,
		Message:      item.Message,
		Source:       item.Source,
		Acknowledged: item.Acknowledged,
		Resolved:     item.Resolved,
		CreatedAt:    item.CreatedAt,
		UpdatedAt:    item.UpdatedAt,
	}
	if item.ResourceType != nil {
		value := *item.ResourceType
		out.ResourceType = &value
	}
	if item.ResourceID != nil {
		value := int64(*item.ResourceID)
		out.ResourceId = &value
	}
	if item.AcknowledgedBy != nil {
		value := int64(*item.AcknowledgedBy)
		out.AcknowledgedBy = &value
	}
	if item.AcknowledgedAt != nil {
		value := *item.AcknowledgedAt
		out.AcknowledgedAt = &value
	}
	if item.ResolvedAt != nil {
		value := *item.ResolvedAt
		out.ResolvedAt = &value
	}
	return &out
}

func optionalStringPtr(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func optionalInt64Ptr(value int64) *int64 {
	if value == 0 {
		return nil
	}
	return &value
}
