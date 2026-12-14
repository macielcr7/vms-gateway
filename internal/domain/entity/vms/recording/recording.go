package recording

import "time"

type Recording struct {
	CapturedDurationMS     *uint64
	ID                     uint64
	DvrID                  uint64
	CameraID               uint64
	UserID                 uint64
	FilePath               string
	SourceFrameRate        string
	Mp4FilePath            string
	Mp4DurationSeconds     *float32
	DurationSeconds        uint32
	StartTime              time.Time
	EndTime                time.Time
	RecordingType          RecordingType
	Status                 string
	ConversionStatus       string
	ConversionGeneration   uint64
	StatusMessage          string
	ReplacementRecordingID uint64
	RootRecordingID        uint64
	ContinuationGeneration uint64
}
