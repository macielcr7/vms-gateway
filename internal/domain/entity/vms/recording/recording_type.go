package recording

type RecordingType string

const (
	RecordingTypeUnspecified RecordingType = "unspecified"
	RecordingTypeManual      RecordingType = "manual"
	RecordingTypeMotion      RecordingType = "motion"
	RecordingTypeScheduled   RecordingType = "scheduled"
)
