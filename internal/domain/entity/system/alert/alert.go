package alert

import "time"

type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

type Alert struct {
	ID             uint64
	AlertType      string
	Severity       Severity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	Acknowledged   bool
	AcknowledgedBy *uint64
	AcknowledgedAt *time.Time
	Resolved       bool
	ResolvedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (s Severity) IsValid() bool {
	switch s {
	case SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical:
		return true
	default:
		return false
	}
}
