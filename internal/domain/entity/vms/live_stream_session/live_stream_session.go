package live_stream_session

import (
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
)

type LiveStreamSession struct {
	ID                  uint64
	DvrID               uint64
	CameraID            uint64
	UserID              uint64
	StreamID            string
	RequestedStreamType camera.StreamType
	EffectiveStreamType camera.StreamType
	StreamSwitchReason  string
	StreamSwitchedAt    time.Time
	CreatedAt           time.Time
	ExpiresAt           time.Time
}

type DeleteResult struct {
	Deleted bool
	Session LiveStreamSession
}
