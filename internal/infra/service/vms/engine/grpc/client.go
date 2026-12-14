package grpcengine

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/infra/service/shared/grpcmeta"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	enginepb "github.com/macielcr7/vms-proto-go/gen/engine"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Client struct {
	svc enginepb.VmsEngineServiceClient
}

type RawClient interface {
	DiscoverDvrCatalogRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (DiscoverDvrCatalogResult, error)
	EnsureDvrSessionRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput) (EnsureDvrSessionResult, error)
	StartLiveRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput) (StartLiveResult, error)
	StopLiveRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (StopLiveResult, error)
	StartRecordRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartRecordInput) (StartRecordResult, error)
	DownloadReplayRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DownloadReplayInput) (DownloadReplayResult, error)
}

type OwnershipConflict struct {
	DvrID         uint64
	OwnerEngineID string
	OwnerAddr     string
	FencingToken  uint64
}

type StartLiveResult struct {
	Accepted          bool
	Message           string
	StreamID          string
	OwnershipConflict *OwnershipConflict
}

type DiscoverDvrCatalogResult struct {
	OK                bool
	Message           string
	Snapshot          interfaces.DvrCatalogSnapshot
	OwnershipConflict *OwnershipConflict
}

type EnsureDvrSessionResult struct {
	OK                bool
	Message           string
	SDKError          uint32
	ErrorDetail       string
	OwnershipConflict *OwnershipConflict
}

type StopLiveResult struct {
	Stopped bool
	Message string
}

type StartRecordResult struct {
	Accepted          bool
	Message           string
	RecordingID       uint64
	OwnershipConflict *OwnershipConflict
}

type DownloadReplayResult struct {
	Accepted          bool
	Message           string
	ReplaySessionID   uint64
	OwnershipConflict *OwnershipConflict
}

type UpdateMediaConversionConfigResult struct {
	Applied bool
	Message string
}

func toCommonRequestContext(rctx requestcontext.RequestContext) *commonpb.RequestContext {
	return &commonpb.RequestContext{
		CorrelationId:  rctx.CorrelationID,
		RequestId:      rctx.RequestID,
		IdempotencyKey: rctx.IdempotencyKey,
		SourceService:  rctx.SourceService,
	}
}

func toCommonStreamType(s camera.StreamType) commonpb.StreamType {
	switch s {
	case camera.StreamTypeMain:
		return commonpb.StreamType_STREAM_TYPE_MAIN
	case camera.StreamTypeSub:
		return commonpb.StreamType_STREAM_TYPE_SUB
	default:
		return commonpb.StreamType_STREAM_TYPE_UNSPECIFIED
	}
}

func toEngineDvrRuntime(in interfaces.DvrRuntime) *enginepb.DvrRuntime {
	return &enginepb.DvrRuntime{
		DvrId:        in.ID,
		IpAddress:    in.IPAddress,
		Port:         in.Port,
		Username:     in.Username,
		Password:     in.Password,
		Manufacturer: in.Manufacturer,
		Model:        in.Model,
	}
}

func mapGRPCError(err error) error {
	if err == nil {
		return nil
	}
	st, ok := status.FromError(err)
	if !ok {
		return interfaces.ErrUnavailable
	}
	switch st.Code() {
	case codes.NotFound:
		return interfaces.ErrNotFound
	case codes.InvalidArgument:
		return interfaces.ErrInvalidArgument
	case codes.Unauthenticated:
		return interfaces.ErrUnauthorized
	case codes.Unavailable, codes.DeadlineExceeded:
		return interfaces.ErrUnavailable
	default:
		return err
	}
}

func mapOwnershipConflict(in *enginepb.OwnershipConflict) *OwnershipConflict {
	if in == nil {
		return nil
	}
	return &OwnershipConflict{
		DvrID:         in.GetDvrId(),
		OwnerEngineID: in.GetOwnerEngineId(),
		OwnerAddr:     in.GetOwnerAddr(),
		FencingToken:  in.GetFencingToken(),
	}
}

func mapDiscoveredCameras(in []*enginepb.DiscoveredCamera) []interfaces.DiscoveredCamera {
	out := make([]interfaces.DiscoveredCamera, 0, len(in))
	for _, item := range in {
		if item == nil {
			continue
		}
		out = append(out, interfaces.DiscoveredCamera{
			Channel:  item.GetChannel(),
			Name:     item.GetName(),
			ReadOK:   item.GetReadOk(),
			SdkError: item.GetSdkError(),
		})
	}
	return out
}

func mapDvrCatalogSnapshot(in *enginepb.DvrCatalogSnapshot) interfaces.DvrCatalogSnapshot {
	if in == nil {
		return interfaces.DvrCatalogSnapshot{}
	}
	return interfaces.DvrCatalogSnapshot{
		ReportedChannels: in.GetReportedChannels(),
		NamedChannels:    in.GetNamedChannels(),
		MachineName:      in.GetMachineName(),
		DeviceTypeSDK:    in.GetDeviceTypeSdk(),
		DeviceTypeSDKEx:  in.GetDeviceTypeSdkEx(),
		SoftwareVersion:  in.GetSoftwareVersion(),
		SerialNumber:     in.GetSerialNumber(),
		Vendor:           in.GetVendor(),
		Cameras:          mapDiscoveredCameras(in.GetCameras()),
	}
}

func (c *Client) DiscoverDvrCatalogRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (DiscoverDvrCatalogResult, error) {
	resp, err := c.svc.DiscoverDvrCatalog(ctx, &enginepb.DiscoverDvrCatalogRequest{
		Context: toCommonRequestContext(rctx),
		Dvr:     toEngineDvrRuntime(in.Dvr),
	})
	if err != nil {
		return DiscoverDvrCatalogResult{}, mapGRPCError(err)
	}
	return DiscoverDvrCatalogResult{
		OK:                resp.GetOk(),
		Message:           resp.GetMessage(),
		Snapshot:          mapDvrCatalogSnapshot(resp.GetSnapshot()),
		OwnershipConflict: mapOwnershipConflict(resp.GetOwnershipConflict()),
	}, nil
}

func (c *Client) DiscoverDvrCatalog(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
	resp, err := c.DiscoverDvrCatalogRaw(ctx, rctx, in)
	if err != nil {
		return false, interfaces.DvrCatalogSnapshot{}, "", err
	}
	return resp.OK, resp.Snapshot, resp.Message, nil
}

func (c *Client) EnsureDvrSessionRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput) (EnsureDvrSessionResult, error) {
	resp, err := c.svc.EnsureDvrSession(ctx, &enginepb.EnsureDvrSessionRequest{
		Context: toCommonRequestContext(rctx),
		Dvr:     toEngineDvrRuntime(in.Dvr),
	})
	if err != nil {
		return EnsureDvrSessionResult{}, mapGRPCError(err)
	}
	return EnsureDvrSessionResult{
		OK:                resp.GetOk(),
		Message:           resp.GetMessage(),
		SDKError:          resp.GetSdkError(),
		ErrorDetail:       resp.GetErrorDetail(),
		OwnershipConflict: mapOwnershipConflict(resp.GetOwnershipConflict()),
	}, nil
}

func (c *Client) EnsureDvrSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
	resp, err := c.EnsureDvrSessionRaw(ctx, rctx, in)
	if err != nil {
		return false, interfaces.DvrSessionCheck{}, err
	}
	return resp.OK, interfaces.DvrSessionCheck{
		Message:     resp.Message,
		SDKError:    resp.SDKError,
		ErrorDetail: resp.ErrorDetail,
	}, nil
}

func (c *Client) StartLiveRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput) (StartLiveResult, error) {
	started := time.Now()
	resp, err := c.svc.StartLive(ctx, &enginepb.StartLiveRequest{
		Context:    toCommonRequestContext(rctx),
		DvrIp:      in.Dvr.IPAddress,
		CameraId:   in.CameraID,
		Channel:    in.Channel,
		StreamType: toCommonStreamType(in.StreamType),
		Dvr:        toEngineDvrRuntime(in.Dvr),
	})
	if err != nil {
		grpcmeta.LogLiveDeadline(ctx, "start_live", started, err)
		return StartLiveResult{}, mapGRPCError(err)
	}
	return StartLiveResult{
		Accepted:          resp.GetAccepted(),
		Message:           resp.GetMessage(),
		StreamID:          resp.GetStreamId(),
		OwnershipConflict: mapOwnershipConflict(resp.GetOwnershipConflict()),
	}, nil
}

func (c *Client) StartLive(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
	resp, err := c.StartLiveRaw(ctx, rctx, in)
	if err != nil {
		return false, "", "", err
	}
	return resp.Accepted, resp.Message, resp.StreamID, nil
}

func (c *Client) StartLiveForSessionRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput, sessionID uint64) (StartLiveResult, error) {
	started := time.Now()
	resp, err := c.svc.StartLiveForSession(ctx, &enginepb.StartLiveForSessionRequest{
		Start: &enginepb.StartLiveRequest{Context: toCommonRequestContext(rctx), DvrIp: in.Dvr.IPAddress, CameraId: in.CameraID,
			Channel: in.Channel, StreamType: toCommonStreamType(in.StreamType), Dvr: toEngineDvrRuntime(in.Dvr)}, SessionId: sessionID,
	})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return StartLiveResult{}, interfaces.ErrUnavailable
		}
		grpcmeta.LogLiveDeadline(ctx, "start_live", started, err)
		return StartLiveResult{}, mapGRPCError(err)
	}
	return StartLiveResult{Accepted: resp.GetAccepted(), Message: resp.GetMessage(), StreamID: resp.GetStreamId(), OwnershipConflict: mapOwnershipConflict(resp.GetOwnershipConflict())}, nil
}

func (c *Client) StartLiveForSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput, sessionID uint64) (bool, string, string, error) {
	resp, err := c.StartLiveForSessionRaw(ctx, rctx, in, sessionID)
	return resp.Accepted, resp.Message, resp.StreamID, err
}

func (c *Client) StopLiveRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (StopLiveResult, error) {
	resp, err := c.svc.StopLive(ctx, &enginepb.StopLiveRequest{
		Context:  toCommonRequestContext(rctx),
		CameraId: in.CameraID,
	})
	if err != nil {
		return StopLiveResult{}, mapGRPCError(err)
	}
	return StopLiveResult{Stopped: resp.GetStopped(), Message: resp.GetMessage()}, nil
}

func (c *Client) StopLive(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (bool, string, error) {
	resp, err := c.StopLiveRaw(ctx, rctx, in)
	if err != nil {
		return false, "", err
	}
	return resp.Stopped, resp.Message, nil
}

// StopLiveIfIdle invokes the versioned conditional operation, without a legacy fallback.
func (c *Client) StopLiveIfIdle(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (bool, string, error) {
	resp, err := c.svc.StopLiveIfIdle(ctx, &enginepb.StopLiveIfIdleRequest{Context: toCommonRequestContext(rctx), CameraId: in.CameraID})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return false, "", interfaces.ErrUnavailable
		}
		return false, "", mapGRPCError(err)
	}
	return resp.GetStopped(), resp.GetMessage(), nil
}

func (c *Client) StartRecordRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartRecordInput) (StartRecordResult, error) {
	req := &enginepb.StartRecordRequest{
		Context:                toCommonRequestContext(rctx),
		DvrIp:                  in.Dvr.IPAddress,
		CameraId:               in.CameraID,
		Channel:                in.Channel,
		StreamType:             toCommonStreamType(in.StreamType),
		DurationSeconds:        in.DurationSeconds,
		FilePath:               in.FilePath,
		Dvr:                    toEngineDvrRuntime(in.Dvr),
		RecordingId:            in.RecordingID,
		ContinuationGeneration: in.ContinuationGeneration,
	}
	if !in.ScheduledEnd.IsZero() {
		req.ScheduledEnd = timestamppb.New(in.ScheduledEnd)
	}
	var resp *enginepb.StartRecordResponse
	var err error
	if in.ContinuationGeneration == 0 {
		resp, err = c.svc.StartRecord(ctx, req)
	} else {
		continuation, startErr := c.svc.StartRecordContinuation(ctx, &enginepb.StartRecordContinuationRequest{Start: req})
		resp, err = continuation.GetResult(), startErr
	}
	if err != nil {
		return StartRecordResult{}, mapGRPCError(err)
	}
	return StartRecordResult{
		Accepted:          resp.GetAccepted(),
		Message:           resp.GetMessage(),
		RecordingID:       resp.GetRecordingId(),
		OwnershipConflict: mapOwnershipConflict(resp.GetOwnershipConflict()),
	}, nil
}

func (c *Client) StartRecord(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartRecordInput) (bool, string, uint64, error) {
	resp, err := c.StartRecordRaw(ctx, rctx, in)
	if err != nil {
		return false, "", 0, err
	}
	return resp.Accepted, resp.Message, resp.RecordingID, nil
}

func (c *Client) DownloadReplayRaw(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DownloadReplayInput) (DownloadReplayResult, error) {
	req := &enginepb.DownloadReplayRequest{
		Context:           toCommonRequestContext(rctx),
		DvrIp:             in.Dvr.IPAddress,
		CameraId:          in.CameraID,
		Channel:           in.Channel,
		StreamType:        toCommonStreamType(in.StreamType),
		StartTime:         timestamppb.New(in.Start),
		EndTime:           timestamppb.New(in.End),
		FilePath:          in.FilePath,
		Dvr:               toEngineDvrRuntime(in.Dvr),
		ReplaySessionId:   in.ReplaySessionID,
		CaptureGeneration: in.CaptureGeneration,
	}
	var resp *enginepb.DownloadReplayResponse
	var err error
	if in.CaptureGeneration == 0 {
		resp, err = c.svc.DownloadReplay(ctx, req)
	} else {
		attempt, attemptErr := c.svc.DownloadReplayAttempt(ctx, &enginepb.DownloadReplayAttemptRequest{Download: req})
		resp, err = attempt.GetResult(), attemptErr
	}
	if err != nil {
		return DownloadReplayResult{}, mapGRPCError(err)
	}
	return DownloadReplayResult{
		Accepted:          resp.GetAccepted(),
		Message:           resp.GetMessage(),
		ReplaySessionID:   resp.GetReplaySessionId(),
		OwnershipConflict: mapOwnershipConflict(resp.GetOwnershipConflict()),
	}, nil
}

func (c *Client) DownloadReplay(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DownloadReplayInput) (bool, string, uint64, error) {
	resp, err := c.DownloadReplayRaw(ctx, rctx, in)
	if err != nil {
		return false, "", 0, err
	}
	return resp.Accepted, resp.Message, resp.ReplaySessionID, nil
}

func (c *Client) UpdateMediaConversionConfig(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.MediaConversionConfigUpdateInput) (UpdateMediaConversionConfigResult, error) {
	resp, err := c.svc.UpdateMediaConversionConfig(ctx, &enginepb.UpdateMediaConversionConfigRequest{
		Context:               toCommonRequestContext(rctx),
		AutoConversionEnabled: in.AutoConversionEnabled,
	})
	if err != nil {
		return UpdateMediaConversionConfigResult{}, mapGRPCError(err)
	}
	return UpdateMediaConversionConfigResult{
		Applied: resp.GetApplied(),
		Message: resp.GetMessage(),
	}, nil
}
