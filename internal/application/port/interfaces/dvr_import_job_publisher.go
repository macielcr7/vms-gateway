package interfaces

import "context"

type DvrImportJobMessage struct {
	JobID               uint64
	RequestedByUserID   uint64
	RequestedAt         string
	OperationKind       string
	SourceName          string
	ValidateAfterImport bool
	Records             []DvrImportJobMessageRecord
}

type DvrImportJobMessageRecord struct {
	ResourceID  uint64
	ExternalRef string
	Dvr         DvrRuntime
	Name        string
	Description string
	Status      string
	MaxChannels uint32
	Cameras     []DvrImportJobMessageCamera
}

type DvrImportJobMessageCamera struct {
	Channel                 uint32
	Name                    string
	Description             string
	Model                   string
	StreamType              string
	Status                  string
	RecordingEnabled        bool
	StreamingEnabled        bool
	ContinuousStreamEnabled bool
}

type DvrImportJobPublisher interface {
	PublishDvrImport(ctx context.Context, message DvrImportJobMessage) error
}
