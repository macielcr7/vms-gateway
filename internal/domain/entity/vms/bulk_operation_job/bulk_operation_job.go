package bulk_operation_job

import "time"

type Job struct {
	ID              uint64
	OperationKind   string
	ScopeKind       string
	ScopeID         uint64
	CreatedByUserID uint64
	Status          string
	StatusMessage   string
	RequestPayload  string
	TotalItems      uint32
	ProcessedItems  uint32
	SucceededItems  uint32
	FailedItems     uint32
	StartedAt       time.Time
	CompletedAt     time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Items           []JobItem
	ItemsPaginated  bool
}

type JobItem struct {
	ID            uint64
	JobID         uint64
	ResourceKind  string
	ResourceID    uint64
	Status        string
	ResultMessage string
	ProcessedAt   time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
