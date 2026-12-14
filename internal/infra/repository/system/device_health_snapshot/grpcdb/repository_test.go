package grpcdb

import (
	"testing"
	"time"

	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestVideoIncidentDoesNotDependOnLastSample(t *testing.T) {
	open, closed := true, false
	for _, flag := range []*bool{nil, &closed, &open} {
		for _, sample := range []*systempb.VideoQuality{nil, {State: "ok", Mode: "tcp", Profile: "sub", Fps: 8, WindowMs: 10000, ObservedAt: timestamppb.New(time.Now())}} {
			in := &systempb.SystemDeviceHealthSnapshot{
				ResourceType: "camera", ResourceId: 12, Name: "Camera", Status: "active", Source: "catalog",
				VideoDegradationOpen: flag, Quality: sample,
			}
			got, err := toDomainSnapshot(in)
			if err != nil {
				t.Fatal(err)
			}
			if actual := got.VideoDegradationOpen; (actual == nil) != (flag == nil) || (actual != nil && *actual != *flag) {
				t.Fatalf("video incident presence or value changed, got %v, want %v", actual, flag)
			}
			if (got.Quality == nil) != (sample == nil) {
				t.Fatal("quality must be independent from an open incident")
			}
		}
	}
}

func TestDeviceStorageSnapshotMapsOnlySummary(t *testing.T) {
	at := time.Now().UTC()
	in := &systempb.SystemDeviceHealthSnapshot{
		ResourceType: "dvr", ResourceId: 19, Name: "DVR", Status: "active", Source: "engine",
		Storage: &systempb.DeviceStorage{
			State: "degraded", DiskCount: 4, FailedDisks: 1, ObservedAt: timestamppb.New(at),
			Channels: []*systempb.StorageChannel{{Channel: 0, Recording: false, Expected: true}},
		},
	}
	got, err := toDomainSnapshot(in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Storage == nil || got.Storage.State != "degraded" || got.Storage.DiskCount != 4 || got.Storage.FailedDisks != 1 || !got.Storage.ObservedAt.Equal(at) {
		t.Fatalf("unexpected storage summary: %+v", got.Storage)
	}

	for _, invalid := range []*systempb.SystemDeviceHealthSnapshot{
		{ResourceType: "dvr", ResourceId: 19, Name: "DVR", Status: "active", Source: "engine", Storage: &systempb.DeviceStorage{State: "healthy", DiskCount: 1}},
		{ResourceType: "camera", ResourceId: 19, Name: "Camera", Status: "active", Source: "engine", Storage: &systempb.DeviceStorage{State: "healthy", DiskCount: 1, ObservedAt: timestamppb.New(at)}},
	} {
		if _, err := toDomainSnapshot(invalid); err == nil {
			t.Fatalf("invalid storage snapshot accepted: %+v", invalid)
		}
	}
}
