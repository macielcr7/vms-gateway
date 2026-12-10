package external_event

import (
	"strings"
	"time"

	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
)

type ExternalEvent struct {
	ID             uint64
	AlertID        uint64
	EventType      string
	Severity       alertentity.Severity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	Deduplicated   bool
	CorrelationID  *string
	RequestID      *string
	IdempotencyKey *string
	SourceService  *string
	RawPayloadJSON string
	CreatedAt      time.Time
}

type RecordInput struct {
	AlertID        uint64
	EventType      string
	Severity       alertentity.Severity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	Deduplicated   bool
	RawPayloadJSON string
}

func (in RecordInput) Normalize() RecordInput {
	in.EventType = strings.TrimSpace(in.EventType)
	in.Title = strings.TrimSpace(in.Title)
	in.Message = strings.TrimSpace(in.Message)
	in.Source = strings.TrimSpace(in.Source)
	in.RawPayloadJSON = strings.TrimSpace(in.RawPayloadJSON)
	if in.ResourceType != nil {
		value := strings.TrimSpace(*in.ResourceType)
		if value == "" {
			in.ResourceType = nil
		} else {
			in.ResourceType = &value
		}
	}
	return in
}

func (in RecordInput) IsValid() bool {
	if in.AlertID == 0 || !in.Severity.IsValid() || in.EventType == "" || in.Title == "" || in.Message == "" || in.Source == "" || in.RawPayloadJSON == "" {
		return false
	}
	if (in.ResourceType == nil) != (in.ResourceID == nil) {
		return false
	}
	if in.ResourceType != nil && *in.ResourceType == "" {
		return false
	}
	return true
}
