package devicehealthsnapshot

import (
	"math"
	"time"
)

const (
	VideoOK     = "ok"
	VideoAbsent = "no_video"
	VideoFrozen = "frozen"
)

// VideoQuality describes one measured live video window on a camera.
type VideoQuality struct {
	State          string
	Profile        string
	Mode           string
	FPS            float64
	BitrateKbps    uint32
	DroppedPackets uint64
	WindowMS       uint32
	ObservedAt     time.Time
}

// IsValid checks the producer's measurement contract. Byte counters can
// include non-video headers, so bitrate alone never establishes video.
func (q VideoQuality) IsValid() bool {
	if (q.Profile != "main" && q.Profile != "sub") || (q.Mode != "tcp" && q.Mode != "mjpeg") ||
		q.WindowMS == 0 || q.WindowMS > 90000 || q.DroppedPackets > math.MaxUint32 ||
		math.IsNaN(q.FPS) || math.IsInf(q.FPS, 0) || q.FPS < 0 {
		return false
	}
	switch q.State {
	case VideoOK:
		return q.FPS > 0
	case VideoAbsent:
		return q.FPS == 0
	case VideoFrozen:
		return true
	default:
		return false
	}
}
