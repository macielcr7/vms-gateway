package grpcdb

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingrecoveryrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_recovery"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type recordingRecoveryMediaClient struct {
	mediapb.VmsDatabaseMediaServiceClient
	getReq  *mediapb.GetRecordingRecoveryRequest
	setReq  *mediapb.SetRecordingRecoveryRequest
	getResp *mediapb.GetRecordingRecoveryResponse
	setResp *mediapb.SetRecordingRecoveryResponse
	getErr  error
	setErr  error
}

func (c *recordingRecoveryMediaClient) GetRecordingRecovery(_ context.Context, req *mediapb.GetRecordingRecoveryRequest, _ ...grpc.CallOption) (*mediapb.GetRecordingRecoveryResponse, error) {
	c.getReq = req
	return c.getResp, c.getErr
}

func (c *recordingRecoveryMediaClient) SetRecordingRecovery(_ context.Context, req *mediapb.SetRecordingRecoveryRequest, _ ...grpc.CallOption) (*mediapb.SetRecordingRecoveryResponse, error) {
	c.setReq = req
	return c.setResp, c.setErr
}

func TestRecordingRecoveryRepositoryMapsRequestsAndReport(t *testing.T) {
	blocked := true
	protoReport := &mediapb.RecordingRecoveryResponse{
		RecoveryBlocked: &blocked, StorageState: "unknown", LastConclusiveState: "unavailable",
		Scope: "camera", TargetId: 81, TargetName: "Lobby", CondominiumId: 12, DvrId: 7,
		Mode: "enabled", MaxSeconds: 900, Revision: 5, EffectiveMode: "enabled",
		EffectiveSource: "dvr", EffectiveMaxSeconds: 600, RuntimeKnown: true,
		SchedulerLimit: 20, SchedulerMaxSeconds: 3600, Restricted: true, Allowed: true,
		ConversionEnabled: true, Queued: 2, Running: 1, Attempts_24H: 8, Recovered_24H: 6,
		Failed_24H: 2, AvgSeconds_24H: 55, Available: 19, CapacityVisible: true,
	}
	client := &recordingRecoveryMediaClient{
		getResp: &mediapb.GetRecordingRecoveryResponse{Report: protoReport},
		setResp: &mediapb.SetRecordingRecoveryResponse{Report: protoReport},
	}
	repo := New(&grpcdbshared.Client{Media: client})
	rctx := requestcontext.RequestContext{UserID: 33, CondominiumID: 12, SourceService: "vms-gateway"}

	got, err := repo.GetRecordingRecovery(t.Context(), rctx, recordingrecoveryrepo.ScopeCamera, 81)
	if err != nil {
		t.Fatalf("GetRecordingRecovery error: %v", err)
	}
	if client.getReq.GetContext().GetUserId() != 33 || client.getReq.GetContext().GetCondominiumId() != 12 || client.getReq.GetScope() != "camera" || client.getReq.GetTargetId() != 81 {
		t.Fatalf("get request=%+v", client.getReq)
	}
	if got.RecoveryBlocked == nil || !*got.RecoveryBlocked || got.StorageState != "unknown" || got.LastConclusiveState != "unavailable" || got.StorageObservedAt != nil {
		t.Fatalf("storage veto: %+v", got)
	}
	if got.TargetName != "Lobby" || got.Revision != 5 || got.MaxSeconds != 900 || got.Attempts24h != 8 || got.AvgSeconds24h != 55 || !got.CapacityVisible {
		t.Fatalf("mapped report=%+v", got)
	}

	params := recordingrecoveryrepo.UpdateParams{
		Scope: recordingrecoveryrepo.ScopeCamera, TargetID: 81, CondominiumID: 12, DVRID: 7,
		Mode: recordingrecoveryrepo.ModeEnabled, MaxSeconds: 900, Revision: 4,
	}
	if _, err := repo.SetRecordingRecovery(t.Context(), rctx, params); err != nil {
		t.Fatalf("SetRecordingRecovery error: %v", err)
	}
	if client.setReq.GetContext().GetUserId() != 33 || client.setReq.GetScope() != "camera" || client.setReq.GetTargetId() != 81 ||
		client.setReq.GetCondominiumId() != 12 || client.setReq.GetDvrId() != 7 || client.setReq.GetMode() != "enabled" ||
		client.setReq.GetMaxSeconds() != 900 || client.setReq.GetRevision() != 4 {
		t.Fatalf("set request=%+v", client.setReq)
	}
}

func TestRecordingRecoveryRepositoryMapsCASConflictAndMissingReport(t *testing.T) {
	client := &recordingRecoveryMediaClient{setErr: status.Error(codes.Aborted, "stale revision")}
	repo := New(&grpcdbshared.Client{Media: client})
	_, err := repo.SetRecordingRecovery(t.Context(), requestcontext.RequestContext{}, recordingrecoveryrepo.UpdateParams{})
	if err != interfaces.ErrConflict {
		t.Fatalf("CAS conflict error=%v", err)
	}

	client.setErr = nil
	client.setResp = &mediapb.SetRecordingRecoveryResponse{}
	if _, err := repo.SetRecordingRecovery(t.Context(), requestcontext.RequestContext{}, recordingrecoveryrepo.UpdateParams{}); err != interfaces.ErrUnavailable {
		t.Fatalf("missing report error=%v", err)
	}
}
