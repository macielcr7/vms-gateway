package systemconfig

import (
	"context"
	"errors"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc"
)

type fakeSystemClient struct {
	systempb.VmsDatabaseSystemServiceClient
	resp *systempb.GetSystemConfigValueResponse
	err  error

	calls int
}

func (f *fakeSystemClient) GetSystemConfigValue(_ context.Context, _ *systempb.GetSystemConfigValueRequest, _ ...grpc.CallOption) (*systempb.GetSystemConfigValueResponse, error) {
	f.calls++
	return f.resp, f.err
}

func (f *fakeSystemClient) SetSystemConfigValue(context.Context, *systempb.SetSystemConfigValueRequest, ...grpc.CallOption) (*systempb.SetSystemConfigValueResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) UpsertSystemAlert(context.Context, *systempb.UpsertSystemAlertRequest, ...grpc.CallOption) (*systempb.UpsertSystemAlertResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) ListSystemAlerts(context.Context, *systempb.ListSystemAlertsRequest, ...grpc.CallOption) (*systempb.ListSystemAlertsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) CountSystemAlerts(context.Context, *systempb.CountSystemAlertsRequest, ...grpc.CallOption) (*systempb.CountSystemAlertsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) ListSystemEvents(context.Context, *systempb.ListSystemEventsRequest, ...grpc.CallOption) (*systempb.ListSystemEventsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) ListSystemEventAcknowledgements(context.Context, *systempb.ListSystemEventAcknowledgementsRequest, ...grpc.CallOption) (*systempb.ListSystemEventAcknowledgementsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) ListSystemDeviceHealthEvents(context.Context, *systempb.ListSystemDeviceHealthEventsRequest, ...grpc.CallOption) (*systempb.ListSystemDeviceHealthEventsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) GetSystemDeviceHealthSnapshots(context.Context, *systempb.GetSystemDeviceHealthSnapshotsRequest, ...grpc.CallOption) (*systempb.GetSystemDeviceHealthSnapshotsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) AcknowledgeSystemAlert(context.Context, *systempb.AcknowledgeSystemAlertRequest, ...grpc.CallOption) (*systempb.AcknowledgeSystemAlertResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) ResolveSystemAlert(context.Context, *systempb.ResolveSystemAlertRequest, ...grpc.CallOption) (*systempb.ResolveSystemAlertResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) AcknowledgeSystemEvent(context.Context, *systempb.AcknowledgeSystemEventRequest, ...grpc.CallOption) (*systempb.AcknowledgeSystemEventResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) ResolveSystemEvent(context.Context, *systempb.ResolveSystemEventRequest, ...grpc.CallOption) (*systempb.ResolveSystemEventResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) RecordSystemExternalEvent(context.Context, *systempb.RecordSystemExternalEventRequest, ...grpc.CallOption) (*systempb.RecordSystemExternalEventResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) UpsertSystemDeviceHealthSnapshots(context.Context, *systempb.UpsertSystemDeviceHealthSnapshotsRequest, ...grpc.CallOption) (*systempb.UpsertSystemDeviceHealthSnapshotsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) ListSystemWebhookEndpoints(context.Context, *systempb.ListSystemWebhookEndpointsRequest, ...grpc.CallOption) (*systempb.ListSystemWebhookEndpointsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) CreateSystemWebhookEndpoint(context.Context, *systempb.CreateSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.CreateSystemWebhookEndpointResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) UpdateSystemWebhookEndpoint(context.Context, *systempb.UpdateSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.UpdateSystemWebhookEndpointResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) DeleteSystemWebhookEndpoint(context.Context, *systempb.DeleteSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.DeleteSystemWebhookEndpointResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) ListSystemWebhookDeliveries(context.Context, *systempb.ListSystemWebhookDeliveriesRequest, ...grpc.CallOption) (*systempb.ListSystemWebhookDeliveriesResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) TestSystemWebhookEndpoint(context.Context, *systempb.TestSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.TestSystemWebhookEndpointResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSystemClient) RetrySystemWebhookDelivery(context.Context, *systempb.RetrySystemWebhookDeliveryRequest, ...grpc.CallOption) (*systempb.RetrySystemWebhookDeliveryResponse, error) {
	return nil, errors.New("not implemented")
}

func TestReplayMaxRangeProvider_FallbackOnNilClient(t *testing.T) {
	p := NewReplayMaxRangeProvider(nil, 60*time.Second, time.Hour)
	got := p.MaxReplayRange(context.Background(), requestcontext.RequestContext{})
	if got != time.Hour {
		t.Fatalf("got=%v, want %v", got, time.Hour)
	}
}

func TestReplayMaxRangeProvider_ParsesSeconds(t *testing.T) {
	client := &fakeSystemClient{resp: &systempb.GetSystemConfigValueResponse{Value: "120"}}
	p := NewReplayMaxRangeProvider(client, 60*time.Second, time.Hour)

	got := p.MaxReplayRange(context.Background(), requestcontext.RequestContext{})
	if got != 2*time.Minute {
		t.Fatalf("got=%v, want %v", got, 2*time.Minute)
	}
	if client.calls != 1 {
		t.Fatalf("calls=%d, want %d", client.calls, 1)
	}
}

func TestReplayMaxRangeProvider_FallbackOnInvalidValue(t *testing.T) {
	client := &fakeSystemClient{resp: &systempb.GetSystemConfigValueResponse{Value: "nope"}}
	p := NewReplayMaxRangeProvider(client, 60*time.Second, time.Hour)

	got := p.MaxReplayRange(context.Background(), requestcontext.RequestContext{})
	if got != time.Hour {
		t.Fatalf("got=%v, want %v", got, time.Hour)
	}
}

func TestReplayMaxRangeProvider_CacheHitAndExpire(t *testing.T) {
	client := &fakeSystemClient{resp: &systempb.GetSystemConfigValueResponse{Value: "60"}}
	p := NewReplayMaxRangeProvider(client, 60*time.Second, time.Hour)

	now := time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return now }

	got1 := p.MaxReplayRange(context.Background(), requestcontext.RequestContext{})
	if got1 != 60*time.Second {
		t.Fatalf("got1=%v, want %v", got1, 60*time.Second)
	}

	client.resp.Value = "120"
	now = now.Add(30 * time.Second)
	got2 := p.MaxReplayRange(context.Background(), requestcontext.RequestContext{})
	if got2 != 60*time.Second {
		t.Fatalf("got2=%v, want cached %v", got2, 60*time.Second)
	}

	now = now.Add(31 * time.Second) // > 60s since first fetch
	got3 := p.MaxReplayRange(context.Background(), requestcontext.RequestContext{})
	if got3 != 120*time.Second {
		t.Fatalf("got3=%v, want %v", got3, 120*time.Second)
	}
	if client.calls != 2 {
		t.Fatalf("calls=%d, want %d", client.calls, 2)
	}
}

func TestReplayMaxRangeProvider_CachesFallbackOnError(t *testing.T) {
	client := &fakeSystemClient{err: errors.New("grpc down")}
	p := NewReplayMaxRangeProvider(client, 60*time.Second, time.Hour)

	now := time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return now }

	got1 := p.MaxReplayRange(context.Background(), requestcontext.RequestContext{})
	if got1 != time.Hour {
		t.Fatalf("got1=%v, want %v", got1, time.Hour)
	}
	got2 := p.MaxReplayRange(context.Background(), requestcontext.RequestContext{})
	if got2 != time.Hour {
		t.Fatalf("got2=%v, want %v", got2, time.Hour)
	}
	if client.calls != 1 {
		t.Fatalf("calls=%d, want %d", client.calls, 1)
	}
}

func (f *fakeSystemClient) ReportDeviceConnectivity(context.Context, *systempb.ReportDeviceConnectivityRequest, ...grpc.CallOption) (*systempb.ReportDeviceConnectivityResponse, error) {
	return &systempb.ReportDeviceConnectivityResponse{}, nil
}

func (f *fakeSystemClient) ReportDeviceVideoQuality(context.Context, *systempb.ReportDeviceConnectivityRequest, ...grpc.CallOption) (*systempb.ReportDeviceConnectivityResponse, error) {
	return &systempb.ReportDeviceConnectivityResponse{}, nil
}
