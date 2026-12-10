package camera_group

import "time"

type RecordingPolicySummary struct {
	Kind           string
	ProfileID      uint64
	ProfileName    string
	MatchedCameras uint32
	TotalCameras   uint32
	ScheduleName   string
	RetentionDays  uint32
}

type RecordingPolicyCoverageRow struct {
	CameraID       uint64
	CameraName     string
	Channel        uint32
	CameraStatus   string
	PolicyKind     string
	PolicySource   string
	ProfileID      uint64
	ProfileName    string
	ScheduleName   string
	ScheduleCount  uint32
	RetentionDays  uint32
	HasSchedule    bool
	Enabled        bool
	ScheduleStatus string
	NextRunTime    time.Time
}

type CameraGroup struct {
	ID                     uint64
	Name                   string
	OwnerUserID            uint64
	DvrID                  uint64
	RecordingProfileID     uint64
	RecordingRetentionDays uint32
	RecordingPolicySummary *RecordingPolicySummary
	CameraIDs              []uint64
	SharedWithRole         bool
	SharedRoleID           uint64
	CreatedAt              time.Time
	UpdatedAt              time.Time
}
