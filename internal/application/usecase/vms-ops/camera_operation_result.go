package vmsops

import "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"

type CameraOperationResult struct {
	Status              string // started|skipped|error
	Message             string
	StreamID            string
	EffectiveStreamType camera.StreamType
	SessionID           uint64
	RecordingID         uint64
	ReplaySessionID     uint64
}
