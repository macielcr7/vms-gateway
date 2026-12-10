package evidence_artifact

import "time"

type EvidenceArtifact struct {
	ID                uint64
	Kind              string
	AssetKind         string
	AssetID           uint64
	DvrID             uint64
	CameraID          uint64
	UserID            uint64
	Status            string
	StatusMessage     string
	FileName          string
	FilePath          string
	ContentType       string
	FileSize          uint64
	SnapshotAtSeconds float64
	ClipStartSeconds  float64
	ClipEndSeconds    float64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
