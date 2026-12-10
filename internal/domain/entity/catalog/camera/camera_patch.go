package camera

type CameraPatch struct {
	DvrID                   *uint64
	Channel                 *uint32
	Name                    *string
	Description             *string
	Model                   *string
	StreamType              *StreamType
	Status                  *CameraStatus
	RecordingEnabled        *bool
	StreamingEnabled        *bool
	ContinuousStreamEnabled *bool
}
