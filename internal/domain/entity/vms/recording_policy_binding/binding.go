package recording_policy_binding

import "time"

const (
	ScopeCameraGroup = "camera_group"
	ScopeCamera      = "camera"
	ScopeSchedule    = "recording_schedule"
)

type Binding struct {
	ID                uint64
	ScopeKind         string
	ScopeID           uint64
	RecordingPolicyID uint64
	RetentionDays     uint32
	CreatedBy         uint64
	UpdatedBy         uint64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
