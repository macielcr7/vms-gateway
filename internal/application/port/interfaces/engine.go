package interfaces

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type DvrRuntime struct {
	ID           uint64
	IPAddress    string
	Port         uint32
	Username     string
	Password     string
	Manufacturer string
	Model        string
}

type DiscoveredCamera struct {
	Channel  uint32
	Name     string
	ReadOK   bool
	SdkError uint32
}

type DvrCatalogSnapshot struct {
	ReportedChannels uint32
	NamedChannels    uint32
	MachineName      string
	DeviceTypeSDK    string
	DeviceTypeSDKEx  string
	SoftwareVersion  string
	SerialNumber     string
	Vendor           string
	Cameras          []DiscoveredCamera
}

type DiscoverDvrCatalogInput struct {
	Dvr DvrRuntime
}

type EnsureDvrSessionInput struct {
	Dvr DvrRuntime
}

type DvrSessionCheck struct {
	Message     string
	SDKError    uint32
	ErrorDetail string
}

type StartLiveInput struct {
	Dvr        DvrRuntime
	CameraID   uint64
	Channel    uint32
	StreamType camera.StreamType
}

// SessionLiveStarter fences a live start against its database session.
type SessionLiveStarter interface {
	StartLiveForSession(context.Context, requestcontext.RequestContext, StartLiveInput, uint64) (bool, string, string, error)
}

// LiveBatchRouter provides an engine scoped to the owner confirmed in one live batch.
type LiveBatchRouter interface {
	RouteLiveBatch(dvrID uint64) EnginePort
}

type StopLiveInput struct {
	DvrID    uint64
	CameraID uint64
}

// IdleLiveStopper stops a producer only after an engine-side, serialized session check.
type IdleLiveStopper interface {
	StopLiveIfIdle(ctx context.Context, rctx requestcontext.RequestContext, in StopLiveInput) (stopped bool, message string, err error)
}

type StartRecordInput struct {
	Dvr                    DvrRuntime
	CameraID               uint64
	Channel                uint32
	StreamType             camera.StreamType
	DurationSeconds        uint32
	FilePath               string
	RecordingID            uint64
	ScheduledEnd           time.Time
	ContinuationGeneration uint64
}

type DownloadReplayInput struct {
	Dvr               DvrRuntime
	CameraID          uint64
	Channel           uint32
	StreamType        camera.StreamType
	Start             time.Time
	End               time.Time
	FilePath          string
	ReplaySessionID   uint64
	CaptureGeneration uint64
}

type MediaConversionConfigUpdateInput struct {
	AutoConversionEnabled bool
}

type MediaConversionConfigNotifier interface {
	NotifyMediaConversionConfig(ctx context.Context, rctx requestcontext.RequestContext, in MediaConversionConfigUpdateInput) error
}

type EnginePort interface {
	DiscoverDvrCatalog(ctx context.Context, rctx requestcontext.RequestContext, in DiscoverDvrCatalogInput) (ok bool, snapshot DvrCatalogSnapshot, message string, err error)
	EnsureDvrSession(ctx context.Context, rctx requestcontext.RequestContext, in EnsureDvrSessionInput) (ok bool, check DvrSessionCheck, err error)
	StartLive(ctx context.Context, rctx requestcontext.RequestContext, in StartLiveInput) (accepted bool, message string, streamID string, err error)
	StopLive(ctx context.Context, rctx requestcontext.RequestContext, in StopLiveInput) (stopped bool, message string, err error)
	StartRecord(ctx context.Context, rctx requestcontext.RequestContext, in StartRecordInput) (accepted bool, message string, recordingID uint64, err error)
	DownloadReplay(ctx context.Context, rctx requestcontext.RequestContext, in DownloadReplayInput) (accepted bool, message string, replaySessionID uint64, err error)
}
