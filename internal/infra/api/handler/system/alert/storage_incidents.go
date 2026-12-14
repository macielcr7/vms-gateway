package alert

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	alerts "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func (h Handler) GetV1SystemStorageIncidents(c *gin.Context, p openapi.GetV1SystemStorageIncidentsParams) {
	h.ctx.ServeAuthJSON(c, "system.storage_incidents.list", "alerts.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if (p.Limit != nil && (*p.Limit < 1 || *p.Limit > 20)) || (p.Offset != nil && (*p.Offset < 0 || *p.Offset > 1000000)) || (p.IncidentId != nil && *p.IncidentId <= 0) {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}
		f := alerts.IncidentFilter{IncludeResolved: p.IncludeResolved != nil && *p.IncludeResolved}
		if p.Limit != nil {
			f.Limit = uint32(*p.Limit)
		}
		if p.Offset != nil {
			f.Offset = uint32(*p.Offset)
		}
		if p.IncidentId != nil {
			f.IncidentID = uint64(*p.IncidentId)
		}
		page, err := h.ctx.Deps.SystemUC.ListStorageIncidents(r.Context(), middleware.RequestContext(r), f)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		out := openapi.StorageIncidentList{Items: make([]openapi.StorageIncident, 0, len(page.Items)), HasMore: page.HasMore}
		for _, i := range page.Items {
			out.Items = append(out.Items, incidentResponse(i))
		}
		return http.StatusOK, out, nil
	})
}

func (h Handler) PatchV1SystemStorageIncidentsIncidentId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "system.storage_incidents.update", "alerts.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var body openapi.StorageIncidentUpdate
		if e := shared.DecodeJSON(r.Body, &body); e != nil {
			return 0, nil, e
		}
		if id <= 0 || body.Revision <= 0 {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}
		command := alerts.IncidentUpdate{ID: uint64(id), Revision: uint64(body.Revision), Action: string(body.Action), DueAt: body.DueAt, MutedUntil: body.MutedUntil}
		if body.Comment != nil {
			command.Comment = *body.Comment
		}
		item, err := h.ctx.Deps.SystemUC.UpdateStorageIncident(r.Context(), middleware.RequestContext(r), command)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.StorageIncidentResult{Item: incidentResponse(item)}, nil
	})
}

func incidentResponse(in alerts.Incident) openapi.StorageIncident {
	out := openapi.StorageIncident{
		Id: int64(in.ID), DvrId: int64(in.DVRID), CondominiumId: int64(in.CondominiumID), OwnerId: int64(in.OwnerID), Revision: int64(in.Revision),
		DvrName: in.DVRName, CondominiumName: in.CondominiumName, OwnerName: in.OwnerName, OpenedAt: in.OpenedAt,
		DueAt: in.DueAt, MutedUntil: in.MutedUntil, RecoveredAt: in.RecoveredAt, ClosedAt: in.ClosedAt,
		Members: make([]openapi.StorageIncidentMember, 0, len(in.Members)), Events: make([]openapi.StorageIncidentEvent, 0, len(in.Events))}
	for _, m := range in.Members {
		out.Members = append(out.Members, openapi.StorageIncidentMember{AlertId: int64(m.AlertID), CameraId: int64(m.CameraID), CameraName: m.CameraName, Channel: int(m.Channel), StartedAt: m.StartedAt, EndedAt: m.EndedAt})
	}
	for _, e := range in.Events {
		out.Events = append(out.Events, openapi.StorageIncidentEvent{Id: int64(e.ID), ActorId: int64(e.ActorID), Action: e.Action, CreatedAt: e.CreatedAt, Comment: e.Comment, Notification: e.Notification})
	}
	return out
}
