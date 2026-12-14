package periodrecordingrequest

import "time"

type PeriodRecordingRequest struct {
	ID              uint64
	DvrID           uint64
	CameraID        uint64
	UserID          uint64
	StartTime       time.Time
	EndTime         time.Time
	ReleaseAt       time.Time
	Status          string
	MediaState      string
	StatusMessage   string
	ReplaySessionID uint64
}
