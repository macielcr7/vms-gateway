package replaysession

import "time"

type ReplaySession struct {
	ID                   uint64
	DvrID                uint64
	CameraID             uint64
	UserID               uint64
	StartTime            time.Time
	EndTime              time.Time
	Status               string
	FilePath             string
	SourceFrameRate      string
	ConversionStatus     string
	ConversionGeneration uint64
	CaptureGeneration    uint64
	Mp4FilePath          string
	Mp4DurationSeconds   *float32
}
