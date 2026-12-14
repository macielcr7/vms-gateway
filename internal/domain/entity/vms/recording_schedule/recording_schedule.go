package recording_schedule

import "time"

type RecordingSchedule struct {
	Runs          []Run
	RunsTruncated bool
	ID            uint64
	DvrID         uint64
	CameraID      uint64
	UserID        uint64
	ScheduleName  string
	ProfileID     uint64
	RetentionDays uint32
	Enabled       bool
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
	Status        string
	LastRunTime   time.Time
	NextRunTime   time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Run struct {
	ScheduledStart time.Time
	RecordingID    uint64
	Outcome        string
	OutcomeReason  string
}
