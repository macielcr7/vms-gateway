package event

import (
	"time"

	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
)

type State string

const (
	StateNew          State = "new"
	StateAcknowledged State = "acknowledged"
	StateResolved     State = "resolved"
)

type Event struct {
	ID             uint64
	AlertID        uint64
	EventType      string
	Severity       alertentity.Severity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	State          State
	AcknowledgedBy *uint64
	AcknowledgedAt *time.Time
	ResolvedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Acknowledgement struct {
	ID                   uint64
	EventID              uint64
	AlertID              uint64
	AcknowledgedBy       *uint64
	AcknowledgedUsername *string
	AcknowledgedFullName *string
	AcknowledgedAt       time.Time
	CreatedAt            time.Time
}

func (s State) IsValid() bool {
	switch s {
	case StateNew, StateAcknowledged, StateResolved:
		return true
	default:
		return false
	}
}
