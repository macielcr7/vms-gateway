package devicehealthevent

import (
	"time"

	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
)

type EventType string

const (
	EventTypeOpened       EventType = "opened"
	EventTypeRepeated     EventType = "repeated"
	EventTypeAcknowledged EventType = "acknowledged"
	EventTypeResolved     EventType = "resolved"
)

type State string

const (
	StateOpen         State = "open"
	StateAcknowledged State = "acknowledged"
	StateResolved     State = "resolved"
)

type Event struct {
	ID                uint64
	AlertID           uint64
	AlertType         string
	EventType         EventType
	State             State
	Severity          alertentity.Severity
	Title             string
	Message           string
	Source            string
	ResourceType      string
	ResourceID        uint64
	AcknowledgedBy    *uint64
	AlertAcknowledged bool
	AlertResolved     bool
	OccurredAt        time.Time
}

func (t EventType) IsValid() bool {
	switch t {
	case EventTypeOpened, EventTypeRepeated, EventTypeAcknowledged, EventTypeResolved:
		return true
	default:
		return false
	}
}

func (s State) IsValid() bool {
	switch s {
	case StateOpen, StateAcknowledged, StateResolved:
		return true
	default:
		return false
	}
}
