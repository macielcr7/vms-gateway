package grpcdb

import (
	"context"
	"errors"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc"
)

type fakeSystemClient struct {
	systempb.VmsDatabaseSystemServiceClient
	getResp *systempb.GetSystemConfigValueResponse
	setResp *systempb.SetSystemConfigValueResponse
	err     error
}

func (f *fakeSystemClient) GetSystemConfigValue(context.Context, *systempb.GetSystemConfigValueRequest, ...grpc.CallOption) (*systempb.GetSystemConfigValueResponse, error) {
	return f.getResp, f.err
}

func (f *fakeSystemClient) SetSystemConfigValue(context.Context, *systempb.SetSystemConfigValueRequest, ...grpc.CallOption) (*systempb.SetSystemConfigValueResponse, error) {
	return f.setResp, f.err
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

func TestRepository_GetValue(t *testing.T) {
	repo := New(&grpcdbshared.Client{System: &fakeSystemClient{
		getResp: &systempb.GetSystemConfigValueResponse{Value: "2026-12-25"},
	}})

	got, err := repo.GetValue(context.Background(), requestcontext.RequestContext{}, "alerts.slack.maintenance_calendar_utc")
	if err != nil {
		t.Fatalf("GetValue error: %v", err)
	}
	if got != "2026-12-25" {
		t.Fatalf("got=%q", got)
	}
}

func TestRepository_SetValue(t *testing.T) {
	repo := New(&grpcdbshared.Client{System: &fakeSystemClient{
		setResp: &systempb.SetSystemConfigValueResponse{Value: ""},
	}})

	got, err := repo.SetValue(context.Background(), requestcontext.RequestContext{}, "alerts.email.maintenance_calendar_utc", "")
	if err != nil {
		t.Fatalf("SetValue error: %v", err)
	}
	if got != "" {
		t.Fatalf("got=%q", got)
	}
}

func (f *fakeSystemClient) ReportDeviceConnectivity(context.Context, *systempb.ReportDeviceConnectivityRequest, ...grpc.CallOption) (*systempb.ReportDeviceConnectivityResponse, error) {
	return &systempb.ReportDeviceConnectivityResponse{}, nil
}

func (f *fakeSystemClient) ReportDeviceVideoQuality(context.Context, *systempb.ReportDeviceConnectivityRequest, ...grpc.CallOption) (*systempb.ReportDeviceConnectivityResponse, error) {
	return &systempb.ReportDeviceConnectivityResponse{}, nil
}
