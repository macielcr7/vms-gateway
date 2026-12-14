package devicehealthsnapshot

import (
	"strings"
	"time"
)

type Source string

const (
	SourceCatalog Source = "catalog"
	SourceEngine  Source = "engine"
)

type Snapshot struct {
	// A newer alert can hide an unresolved video incident in the inventory.
	VideoDegradationOpen    *bool
	ConnectivityAlertOpen   *bool
	Quality                 *VideoQuality
	Storage                 *DeviceStorage
	LastSignalAt            *time.Time
	ID                      uint64
	ResourceType            string
	ResourceID              uint64
	Name                    string
	Status                  string
	Source                  Source
	Manufacturer            *string
	Model                   *string
	SerialNumber            *string
	FirmwareVersion         *string
	DvrID                   *uint64
	Channel                 *uint32
	RecordingEnabled        *bool
	StreamingEnabled        *bool
	ContinuousStreamEnabled *bool
	CapturedAt              time.Time
}

type Ref struct {
	ResourceType string
	ResourceID   uint64
}

func (s Snapshot) Normalize() Snapshot {
	s.ResourceType = strings.ToLower(strings.TrimSpace(s.ResourceType))
	s.Name = strings.TrimSpace(s.Name)
	s.Status = strings.ToLower(strings.TrimSpace(s.Status))
	s.Source = Source(strings.ToLower(strings.TrimSpace(string(s.Source))))
	s.Manufacturer = trimOptionalString(s.Manufacturer)
	s.Model = trimOptionalString(s.Model)
	s.SerialNumber = trimOptionalString(s.SerialNumber)
	s.FirmwareVersion = trimOptionalString(s.FirmwareVersion)
	return s
}

func (s Snapshot) IsValid() bool {
	if s.ResourceType != "dvr" && s.ResourceType != "camera" {
		return false
	}
	if s.ResourceID == 0 || s.Name == "" {
		return false
	}
	switch s.Status {
	case "active", "inactive", "error", "offline":
	default:
		return false
	}
	switch s.Source {
	case SourceCatalog, SourceEngine:
	default:
		return false
	}
	if s.DvrID != nil && *s.DvrID == 0 {
		return false
	}
	if s.Storage != nil && (s.ResourceType != "dvr" || !s.Storage.IsValid()) {
		return false
	}
	return true
}

func trimOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
