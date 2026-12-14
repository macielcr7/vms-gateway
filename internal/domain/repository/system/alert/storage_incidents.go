package alert

import (
	"context"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"time"
)

type IncidentFilter struct {
	Limit, Offset   uint32
	IncidentID      uint64
	IncludeResolved bool
}
type IncidentUpdate struct {
	ID, Revision      uint64
	Action, Comment   string
	DueAt, MutedUntil *time.Time
}
type IncidentMember struct {
	AlertID, CameraID uint64
	Channel           uint32
	CameraName        string
	StartedAt         time.Time
	EndedAt           *time.Time
}
type IncidentEvent struct {
	ID, ActorID     uint64
	Action, Comment string
	CreatedAt       time.Time
	Notification    bool
}
type Incident struct {
	ID, DVRID, CondominiumID, OwnerID, Revision uint64
	DVRName, CondominiumName, OwnerName         string
	OpenedAt                                    time.Time
	RecoveredAt, ClosedAt, DueAt, MutedUntil    *time.Time
	Members                                     []IncidentMember
	Events                                      []IncidentEvent
}
type IncidentPage struct {
	Items   []Incident
	HasMore bool
}
type IncidentRepository interface {
	ListStorageIncidents(context.Context, requestcontext.RequestContext, IncidentFilter) (IncidentPage, error)
	UpdateStorageIncident(context.Context, requestcontext.RequestContext, IncidentUpdate) (Incident, error)
}
