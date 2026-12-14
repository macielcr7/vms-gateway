package devicehealthsnapshot

import "time"

const (
	StorageHealthy     = "healthy"
	StorageDegraded    = "degraded"
	StorageUnavailable = "unavailable"
	StorageMissing     = "missing"
	StorageUnknown     = "unknown"

	StorageMaxDisks    = 256
	StorageMaxChannels = 256
	StorageMaxChannel  = 65535
)

// DeviceStorage is the latest summary of a DVR's local storage health.
// Per-channel recording flags are accepted during ingestion and are not stored here.
type DeviceStorage struct {
	State                    string
	DiskCount                uint32
	FailedDisks              uint32
	ObservedAt               time.Time
	LastConclusiveState      string
	LastConclusiveObservedAt *time.Time
	RecoveryBlocked          *bool
}

// IsValid checks storage state, counters, and observation time.
func (s DeviceStorage) IsValid() bool {
	if s.ObservedAt.IsZero() || s.DiskCount > StorageMaxDisks || s.FailedDisks > s.DiskCount {
		return false
	}

	switch s.State {
	case StorageHealthy:
		return s.DiskCount > 0 && s.FailedDisks == 0
	case StorageDegraded:
		return s.DiskCount > 0 && s.FailedDisks > 0
	case StorageUnavailable:
		return s.DiskCount > 0 && s.FailedDisks > 0
	case StorageUnknown:
		return true
	case StorageMissing:
		return s.DiskCount == 0 && s.FailedDisks == 0
	default:
		return false
	}
}
