package grpcdb

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	reception "github.com/macielcr7/vms-gateway/internal/domain/entity/system/video_reception"
	shared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	pb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct{ client *shared.Client }

func New(client *shared.Client) *Repository { return &Repository{client: client} }

func (r *Repository) Report(ctx context.Context, actor requestcontext.RequestContext, samples []reception.Sample) (uint32, error) {
	req := &pb.ReportVideoReceptionRequest{Context: shared.ToCommonRequestContext(actor), Items: make([]*pb.VideoReceptionSample, len(samples))}
	for i, s := range samples {
		req.Items[i] = &pb.VideoReceptionSample{SessionId: s.SessionID, CameraId: s.CameraID, Profile: s.Profile,
			Received: s.Received, Lost: s.Lost, DurationMs: s.DurationMS, ObservedAt: timestamppb.New(s.ObservedAt)}
	}
	resp, err := r.client.System.ReportVideoReception(ctx, req)
	if err != nil {
		return 0, shared.MapGRPCError(err)
	}
	return resp.GetAccepted(), nil
}

func (r *Repository) List(ctx context.Context, actor requestcontext.RequestContext, cameraID uint64, days uint32) (reception.History, error) {
	resp, err := r.client.System.ListVideoReception(ctx, &pb.ListVideoReceptionRequest{Context: shared.ToCommonRequestContext(actor), CameraId: cameraID, Days: days})
	if err != nil {
		return reception.History{}, shared.MapGRPCError(err)
	}
	result := reception.History{Items: make([]reception.Hour, len(resp.GetItems())), AlertOpen: resp.GetAlertOpen()}
	for i, h := range resp.GetItems() {
		result.Items[i] = reception.Hour{HourStart: h.GetHourStart().AsTime(), Profile: h.GetProfile(), Windows: h.GetWindows(), Received: h.GetReceived(),
			Lost: h.GetLost(), LossWindows: h.GetLossWindows(), LastObservedAt: h.GetLastObservedAt().AsTime()}
	}
	return result, nil
}
