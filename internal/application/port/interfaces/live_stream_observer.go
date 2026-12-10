package interfaces

type LiveStreamObserver interface {
	ObserveLiveStreamSwitch(reason, fromStreamType, toStreamType, status string)
	SetLiveStreamEffectiveType(cameraID, dvrID uint64, streamType string)
}
