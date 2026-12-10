package dashboardsummary

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	systemuc "github.com/macielcr7/vms-gateway/internal/application/usecase/system"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func (h Handler) GetV1SystemFleetInventory(c *gin.Context, params openapi.GetV1SystemFleetInventoryParams) {
	h.ctx.ServeAuthJSON(c, "system.fleet_inventory.list", "dashboard.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, nil, nil, nil)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		filter := systemuc.FleetInventoryFilter{
			DeviceType: systemuc.FleetInventoryDeviceTypeDvr,
			Pagination: pagination.Pagination{
				Page:    p.Page,
				PerPage: p.PerPage,
			},
		}

		if params.DeviceType != nil {
			filter.DeviceType = systemuc.FleetInventoryDeviceType(string(*params.DeviceType))
		}
		if params.Status != nil {
			filter.Status = string(*params.Status)
		}
		if params.AttentionOnly != nil {
			filter.AttentionOnly = *params.AttentionOnly
		}
		if params.WithAlert != nil {
			filter.WithAlert = *params.WithAlert
		}
		if params.LastAlertSeverity != nil {
			filter.LastAlertSeverity = string(*params.LastAlertSeverity)
		}
		if params.LastAlertState != nil {
			filter.LastAlertState = string(*params.LastAlertState)
		}
		if params.Query != nil {
			filter.Query = *params.Query
		}

		out, err := h.ctx.Deps.SystemUC.ListFleetInventory(r.Context(), middleware.RequestContext(r), filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		items := make([]openapi.SystemFleetInventoryItem, 0, len(out.Items))
		for _, item := range out.Items {
			payload := openapi.SystemFleetInventoryItem{
				Id:         int64(item.ID),
				DeviceType: openapi.SystemFleetInventoryItemDeviceType(item.DeviceType),
				Name:       item.Name,
				Status:     openapi.SystemFleetInventoryItemStatus(item.Status),
				UpdatedAt:  item.UpdatedAt,
				LastAlert:  toOpenAPISystemAlertPtr(item.LastAlert),
			}
			if item.DvrID != nil {
				value := int64(*item.DvrID)
				payload.DvrId = &value
			}
			if item.Channel != nil {
				value := int64(*item.Channel)
				payload.Channel = &value
			}
			if item.Manufacturer != nil {
				value := *item.Manufacturer
				payload.Manufacturer = &value
			}
			if item.Model != nil {
				value := *item.Model
				payload.Model = &value
			}
			if item.SerialNumber != nil {
				value := *item.SerialNumber
				payload.SerialNumber = &value
			}
			if item.LatestSnapshot != nil {
				payload.LatestSnapshot = &openapi.SystemDeviceHealthSnapshot{
					Id:                      int64(item.LatestSnapshot.ID),
					ResourceType:            openapi.SystemDeviceHealthSnapshotResourceType(item.LatestSnapshot.ResourceType),
					ResourceId:              int64(item.LatestSnapshot.ResourceID),
					Name:                    item.LatestSnapshot.Name,
					Status:                  openapi.SystemDeviceHealthSnapshotStatus(item.LatestSnapshot.Status),
					Source:                  openapi.SystemDeviceHealthSnapshotSource(item.LatestSnapshot.Source),
					Manufacturer:            item.LatestSnapshot.Manufacturer,
					Model:                   item.LatestSnapshot.Model,
					SerialNumber:            item.LatestSnapshot.SerialNumber,
					FirmwareVersion:         item.LatestSnapshot.FirmwareVersion,
					CapturedAt:              item.LatestSnapshot.CapturedAt,
					RecordingEnabled:        item.LatestSnapshot.RecordingEnabled,
					StreamingEnabled:        item.LatestSnapshot.StreamingEnabled,
					ContinuousStreamEnabled: item.LatestSnapshot.ContinuousStreamEnabled,
				}
				if item.LatestSnapshot.DvrID != nil {
					value := int64(*item.LatestSnapshot.DvrID)
					payload.LatestSnapshot.DvrId = &value
				}
				if item.LatestSnapshot.Channel != nil {
					value := int64(*item.LatestSnapshot.Channel)
					payload.LatestSnapshot.Channel = &value
				}
			}
			items = append(items, payload)
		}

		return http.StatusOK, openapi.SystemFleetInventoryResponse{
			Items: items,
			Meta: openapi.PaginationMeta{
				Page:    int(out.Meta.Page),
				PerPage: int(out.Meta.PerPage),
				Total:   int(out.Meta.Total),
			},
		}, nil
	})
}

func (h Handler) GetV1SystemFleetInventoryExport(c *gin.Context, params openapi.GetV1SystemFleetInventoryExportParams) {
	handler := h.ctx.Mw.WrapAuth("system.fleet_inventory.export", "dashboard.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter := systemuc.FleetInventoryFilter{
			DeviceType: systemuc.FleetInventoryDeviceTypeDvr,
		}
		if params.DeviceType != nil {
			filter.DeviceType = systemuc.FleetInventoryDeviceType(string(*params.DeviceType))
		}
		if params.Status != nil {
			filter.Status = string(*params.Status)
		}
		if params.AttentionOnly != nil {
			filter.AttentionOnly = *params.AttentionOnly
		}
		if params.WithAlert != nil {
			filter.WithAlert = *params.WithAlert
		}
		if params.LastAlertSeverity != nil {
			filter.LastAlertSeverity = string(*params.LastAlertSeverity)
		}
		if params.LastAlertState != nil {
			filter.LastAlertState = string(*params.LastAlertState)
		}
		if params.Query != nil {
			filter.Query = *params.Query
		}

		payload, err := h.ctx.Deps.SystemUC.ExportFleetInventoryCSV(r.Context(), middleware.RequestContext(r), filter)
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", buildFleetInventoryExportFilename(filter)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	handler.ServeHTTP(c.Writer, c.Request)
}

func buildFleetInventoryExportFilename(filter systemuc.FleetInventoryFilter) string {
	deviceType := "dvr"
	if filter.DeviceType == systemuc.FleetInventoryDeviceTypeCamera {
		deviceType = "camera"
	}
	status := "all"
	if filter.AttentionOnly {
		status = "attention"
	} else if filter.Status != "" {
		status = filter.Status
	}
	extra := make([]string, 0, 3)
	if filter.WithAlert {
		extra = append(extra, "with-alert")
	}
	if severity := strings.TrimSpace(filter.LastAlertSeverity); severity != "" {
		extra = append(extra, "severity-"+severity)
	}
	if state := strings.TrimSpace(filter.LastAlertState); state != "" {
		extra = append(extra, "state-"+state)
	}
	if len(extra) > 0 {
		status = status + "-" + strings.Join(extra, "-")
	}
	return fmt.Sprintf("fleet-inventory-%s-%s-%s.csv", deviceType, status, time.Now().UTC().Format("20060102T150405Z"))
}
