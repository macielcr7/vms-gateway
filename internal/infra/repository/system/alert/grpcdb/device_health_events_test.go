package grpcdb

import (
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	snapshot "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	health "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestAvailabilityAndVideoSignal(t *testing.T) {
	at := time.Now().UTC()
	percent := 50.0
	client := &fakeSystemAlertClient{deviceHealthResp: &systempb.ListSystemDeviceHealthEventsResponse{
		Availability: &systempb.DeviceAvailability{IncidentCount: 1, RepeatCount: 3, SampleCount: 2, ValidSampleCount: 1, FrozenCount: 1, SampledAvailabilityPercent: &percent, QualityPartial: true, LastFailureAt: timestamppb.New(at)},
	}}
	repo := New(&grpcdbshared.Client{System: client})
	rc := requestcontext.RequestContext{SourceService: "vms-engine"}
	for _, include := range []bool{false, true} {
		page, err := repo.ListDeviceHealthEvents(t.Context(), rc, health.ListFilter{ResourceType: "camera", ResourceID: 17, IncludeAvailability: include})
		if err != nil || client.deviceHealthReq.IncludeAvailability != include || (page.Availability != nil) != include {
			t.Fatalf("summary requested=%v, err=%v", include, err)
		}
		if a := page.Availability; include && (a.SampleCount != 2 || a.ValidSampleCount != 1 || a.FrozenCount != 1 || a.SampledAvailabilityPercent == nil || *a.SampledAvailabilityPercent != 50 || !a.QualityPartial || a.IncidentCount != 1 || a.RepeatCount != 3 || !a.LastFailureAt.Equal(at) || a.LastResolutionAt != nil || a.MeanResolutionSeconds != nil) {
			t.Fatalf("summary %+v", a)
		}
	}
	camera, channel := uint64(17), uint32(0)
	n, err := repo.ReportDeviceConnectivity(t.Context(), rc, health.Signal{DvrID: 2, CameraID: &camera, Channel: &channel, ObservedAt: at})
	if err != nil || n != 1 || client.connectivityReq.Channel == nil || client.connectivityReq.GetContext().GetSourceService() != "vms-engine" || !client.connectivityReq.ObservedAt.AsTime().Equal(at) {
		t.Fatalf("report count=%d, err=%v", n, err)
	}

	client.connectivityReq = nil
	n, err = repo.ReportDeviceConnectivity(t.Context(), rc, health.Signal{DvrID: 2, CameraID: &camera, Channel: &channel, ObservedAt: at, Quality: &snapshot.VideoQuality{
		State: "frozen", Mode: "tcp", Profile: "sub", WindowMS: 10000, DroppedPackets: 42,
	}})
	q := client.qualityReq.GetQuality()
	if err != nil || n != 0 || client.connectivityReq != nil || q.GetDroppedPackets() != 42 || q.GetState() != "frozen" || q.GetWindowMs() != 10000 {
		t.Fatalf("negative sample sent to wrong RPC or corrupted: %+v %v", q, err)
	}
}

func TestReportDeviceStorageMapsRequest(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Millisecond)
	client := &fakeSystemAlertClient{}
	repo := New(&grpcdbshared.Client{System: client})
	rc := requestcontext.RequestContext{SourceService: "vms-engine", RequestID: "request-1"}
	resolved, err := repo.ReportDeviceStorage(t.Context(), rc, health.StorageSignal{
		DvrID: 19,
		Storage: snapshot.DeviceStorage{
			State: snapshot.StorageDegraded, DiskCount: 4, FailedDisks: 1, ObservedAt: at,
		},
		Channels: []health.StorageChannel{{Channel: 0, Recording: false, Expected: true}, {Channel: 65535, Recording: true, Expected: false}},
	})
	if err != nil || resolved != 3 {
		t.Fatalf("resolved=%d err=%v", resolved, err)
	}
	req := client.storageReq
	if req == nil || req.DvrId != 19 || req.Context.GetSourceService() != "vms-engine" || req.Context.GetRequestId() != "request-1" || !req.ObservedAt.AsTime().Equal(at) {
		t.Fatalf("unexpected RPC request: %+v", req)
	}
	storage := req.GetStorage()
	if storage.GetState() != snapshot.StorageDegraded || storage.GetDiskCount() != 4 || storage.GetFailedDisks() != 1 || storage.GetObservedAt() != nil || len(storage.GetChannels()) != 2 {
		t.Fatalf("unexpected storage payload: %+v", storage)
	}
	if storage.Channels[0].GetChannel() != 0 || storage.Channels[0].GetRecording() || !storage.Channels[0].GetExpected() ||
		storage.Channels[1].GetChannel() != 65535 || !storage.Channels[1].GetRecording() || storage.Channels[1].GetExpected() {
		t.Fatalf("channel flags changed: %+v", storage.Channels)
	}
}
