package interfaces

import "context"

type ManualConversionPublisher interface {
	PublishRecording(ctx context.Context, recordingID uint64, sourceFilePath string) error
	PublishReplay(ctx context.Context, replaySessionID uint64, sourceFilePath string) error
}
