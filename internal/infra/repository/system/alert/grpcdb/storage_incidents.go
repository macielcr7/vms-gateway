package grpcdb

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alerts "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	shared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	pb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ alerts.IncidentRepository = (*Repository)(nil)

func (r *Repository) ListStorageIncidents(ctx context.Context, rc requestcontext.RequestContext, f alerts.IncidentFilter) (alerts.IncidentPage, error) {
	res, err := r.client.System.ListStorageIncidents(ctx, &pb.ListStorageIncidentsRequest{
		Context: shared.ToCommonRequestContext(rc), Limit: f.Limit, Offset: f.Offset, IncidentId: f.IncidentID, IncludeResolved: f.IncludeResolved,
	})
	if err != nil {
		return alerts.IncidentPage{}, shared.MapGRPCError(err)
	}
	if res == nil || len(res.Items) > int(f.Limit) {
		return alerts.IncidentPage{}, interfaces.ErrUnavailable
	}
	out := alerts.IncidentPage{HasMore: res.HasMore}
	for _, item := range res.Items {
		row, err := mapIncident(item, rc.CondominiumID, f.IncidentID)
		if err != nil {
			return alerts.IncidentPage{}, err
		}
		out.Items = append(out.Items, row)
	}
	return out, nil
}

func (r *Repository) UpdateStorageIncident(ctx context.Context, rc requestcontext.RequestContext, c alerts.IncidentUpdate) (alerts.Incident, error) {
	res, err := r.client.System.UpdateStorageIncident(ctx, &pb.UpdateStorageIncidentRequest{
		Context: shared.ToCommonRequestContext(rc), IncidentId: c.ID, Revision: c.Revision, Action: c.Action, Comment: c.Comment,
		DueAt: shared.TimeToTsOptional(c.DueAt), MutedUntil: shared.TimeToTsOptional(c.MutedUntil),
	})
	if err != nil {
		return alerts.Incident{}, shared.MapGRPCError(err)
	}
	return mapIncident(res.GetItem(), rc.CondominiumID, c.ID)
}

func incidentTime(ts *timestamppb.Timestamp) *time.Time {
	if !ts.IsValid() {
		return nil
	}
	at := ts.AsTime()
	return &at
}

func mapIncident(in *pb.StorageIncident, scope, id uint64) (alerts.Incident, error) {
	if in.GetId() == 0 || in.DvrId == 0 || in.Revision == 0 || !in.OpenedAt.IsValid() ||
		(scope != 0 && in.CondominiumId != scope) || (id != 0 && in.Id != id) {
		return alerts.Incident{}, interfaces.ErrUnavailable
	}
	out := alerts.Incident{
		ID: in.Id, DVRID: in.DvrId, DVRName: in.DvrName, CondominiumID: in.CondominiumId, CondominiumName: in.CondominiumName,
		OwnerID: in.OwnerId, OwnerName: in.OwnerName, Revision: in.Revision, OpenedAt: in.OpenedAt.AsTime(),
		RecoveredAt: incidentTime(in.RecoveredAt), ClosedAt: incidentTime(in.ClosedAt), DueAt: incidentTime(in.DueAt), MutedUntil: incidentTime(in.MutedUntil),
	}
	for _, m := range in.Members {
		if m.GetAlertId() == 0 || !m.StartedAt.IsValid() {
			return alerts.Incident{}, interfaces.ErrUnavailable
		}
		out.Members = append(out.Members, alerts.IncidentMember{AlertID: m.AlertId, CameraID: m.CameraId, CameraName: m.CameraName, Channel: m.Channel, StartedAt: m.StartedAt.AsTime(), EndedAt: incidentTime(m.EndedAt)})
	}
	for _, e := range in.Events {
		if e.GetId() == 0 || !e.CreatedAt.IsValid() {
			return alerts.Incident{}, interfaces.ErrUnavailable
		}
		out.Events = append(out.Events, alerts.IncidentEvent{ID: e.Id, ActorID: e.ActorId, Action: e.Action, Comment: e.Comment, CreatedAt: e.CreatedAt.AsTime(), Notification: e.Notification})
	}
	return out, nil
}
