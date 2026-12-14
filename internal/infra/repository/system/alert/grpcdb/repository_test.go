package grpcdb

import (
	"context"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	evententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/event"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	eventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/event"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeSystemAlertClient struct {
	systempb.VmsDatabaseSystemServiceClient
	qualityReq       *systempb.ReportDeviceConnectivityRequest
	connectivityReq  *systempb.ReportDeviceConnectivityRequest
	storageReq       *systempb.ReportDeviceStorageRequest
	upsertResp       *systempb.UpsertSystemAlertResponse
	listResp         *systempb.ListSystemAlertsResponse
	eventListResp    *systempb.ListSystemEventsResponse
	deviceHealthResp *systempb.ListSystemDeviceHealthEventsResponse
	ackResp          *systempb.AcknowledgeSystemAlertResponse
	eventAckResp     *systempb.AcknowledgeSystemEventResponse
	resolveResp      *systempb.ResolveSystemAlertResponse
	eventResolveResp *systempb.ResolveSystemEventResponse
	upsertReq        *systempb.UpsertSystemAlertRequest
	listReq          *systempb.ListSystemAlertsRequest
	eventListReq     *systempb.ListSystemEventsRequest
	deviceHealthReq  *systempb.ListSystemDeviceHealthEventsRequest
	ackReq           *systempb.AcknowledgeSystemAlertRequest
	eventAckReq      *systempb.AcknowledgeSystemEventRequest
	resolveReq       *systempb.ResolveSystemAlertRequest
	eventResolveReq  *systempb.ResolveSystemEventRequest
}

func (f *fakeSystemAlertClient) ReportDeviceConnectivity(_ context.Context, req *systempb.ReportDeviceConnectivityRequest, _ ...grpc.CallOption) (*systempb.ReportDeviceConnectivityResponse, error) {
	f.connectivityReq = req
	return &systempb.ReportDeviceConnectivityResponse{ResolvedCount: 1}, nil
}

func (f *fakeSystemAlertClient) ReportDeviceStorage(_ context.Context, req *systempb.ReportDeviceStorageRequest, _ ...grpc.CallOption) (*systempb.ReportDeviceStorageResponse, error) {
	f.storageReq = req
	return &systempb.ReportDeviceStorageResponse{ResolvedCount: 3}, nil
}

func (f *fakeSystemAlertClient) GetSystemConfigValue(context.Context, *systempb.GetSystemConfigValueRequest, ...grpc.CallOption) (*systempb.GetSystemConfigValueResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) SetSystemConfigValue(context.Context, *systempb.SetSystemConfigValueRequest, ...grpc.CallOption) (*systempb.SetSystemConfigValueResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) UpsertSystemAlert(_ context.Context, in *systempb.UpsertSystemAlertRequest, _ ...grpc.CallOption) (*systempb.UpsertSystemAlertResponse, error) {
	f.upsertReq = in
	return f.upsertResp, nil
}

func (f *fakeSystemAlertClient) ListSystemAlerts(_ context.Context, in *systempb.ListSystemAlertsRequest, _ ...grpc.CallOption) (*systempb.ListSystemAlertsResponse, error) {
	f.listReq = in
	return f.listResp, nil
}

func (f *fakeSystemAlertClient) CountSystemAlerts(context.Context, *systempb.CountSystemAlertsRequest, ...grpc.CallOption) (*systempb.CountSystemAlertsResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) ListSystemEvents(_ context.Context, in *systempb.ListSystemEventsRequest, _ ...grpc.CallOption) (*systempb.ListSystemEventsResponse, error) {
	f.eventListReq = in
	return f.eventListResp, nil
}

func (f *fakeSystemAlertClient) ListSystemEventAcknowledgements(context.Context, *systempb.ListSystemEventAcknowledgementsRequest, ...grpc.CallOption) (*systempb.ListSystemEventAcknowledgementsResponse, error) {
	return &systempb.ListSystemEventAcknowledgementsResponse{}, nil
}

func (f *fakeSystemAlertClient) ListSystemDeviceHealthEvents(_ context.Context, in *systempb.ListSystemDeviceHealthEventsRequest, _ ...grpc.CallOption) (*systempb.ListSystemDeviceHealthEventsResponse, error) {
	f.deviceHealthReq = in
	return f.deviceHealthResp, nil
}

func (f *fakeSystemAlertClient) GetSystemDeviceHealthSnapshots(context.Context, *systempb.GetSystemDeviceHealthSnapshotsRequest, ...grpc.CallOption) (*systempb.GetSystemDeviceHealthSnapshotsResponse, error) {
	return &systempb.GetSystemDeviceHealthSnapshotsResponse{}, nil
}

func (f *fakeSystemAlertClient) AcknowledgeSystemAlert(_ context.Context, in *systempb.AcknowledgeSystemAlertRequest, _ ...grpc.CallOption) (*systempb.AcknowledgeSystemAlertResponse, error) {
	f.ackReq = in
	return f.ackResp, nil
}

func (f *fakeSystemAlertClient) AcknowledgeSystemEvent(_ context.Context, in *systempb.AcknowledgeSystemEventRequest, _ ...grpc.CallOption) (*systempb.AcknowledgeSystemEventResponse, error) {
	f.eventAckReq = in
	return f.eventAckResp, nil
}

func (f *fakeSystemAlertClient) ResolveSystemAlert(_ context.Context, in *systempb.ResolveSystemAlertRequest, _ ...grpc.CallOption) (*systempb.ResolveSystemAlertResponse, error) {
	f.resolveReq = in
	return f.resolveResp, nil
}

func (f *fakeSystemAlertClient) ResolveSystemEvent(_ context.Context, in *systempb.ResolveSystemEventRequest, _ ...grpc.CallOption) (*systempb.ResolveSystemEventResponse, error) {
	f.eventResolveReq = in
	return f.eventResolveResp, nil
}

func (f *fakeSystemAlertClient) RecordSystemExternalEvent(context.Context, *systempb.RecordSystemExternalEventRequest, ...grpc.CallOption) (*systempb.RecordSystemExternalEventResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) UpsertSystemDeviceHealthSnapshots(context.Context, *systempb.UpsertSystemDeviceHealthSnapshotsRequest, ...grpc.CallOption) (*systempb.UpsertSystemDeviceHealthSnapshotsResponse, error) {
	return &systempb.UpsertSystemDeviceHealthSnapshotsResponse{}, nil
}

func (f *fakeSystemAlertClient) ListSystemWebhookEndpoints(context.Context, *systempb.ListSystemWebhookEndpointsRequest, ...grpc.CallOption) (*systempb.ListSystemWebhookEndpointsResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) CreateSystemWebhookEndpoint(context.Context, *systempb.CreateSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.CreateSystemWebhookEndpointResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) UpdateSystemWebhookEndpoint(context.Context, *systempb.UpdateSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.UpdateSystemWebhookEndpointResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) DeleteSystemWebhookEndpoint(context.Context, *systempb.DeleteSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.DeleteSystemWebhookEndpointResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) ListSystemWebhookDeliveries(context.Context, *systempb.ListSystemWebhookDeliveriesRequest, ...grpc.CallOption) (*systempb.ListSystemWebhookDeliveriesResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) TestSystemWebhookEndpoint(context.Context, *systempb.TestSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.TestSystemWebhookEndpointResponse, error) {
	return nil, nil
}

func (f *fakeSystemAlertClient) RetrySystemWebhookDelivery(context.Context, *systempb.RetrySystemWebhookDeliveryRequest, ...grpc.CallOption) (*systempb.RetrySystemWebhookDeliveryResponse, error) {
	return nil, nil
}

func TestNew_AssignsClient(t *testing.T) {
	client := &grpcdbshared.Client{}
	repo := New(client)
	if repo == nil || repo.client != client {
		t.Fatalf("repo=%+v", repo)
	}
}

func TestRepository_UpsertAlert_MapsRequestAndResponse(t *testing.T) {
	resourceType := "recording"
	resourceID := uint64(15)
	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	client := &fakeSystemAlertClient{
		upsertResp: &systempb.UpsertSystemAlertResponse{
			Alert: &systempb.SystemAlert{
				Id:           9,
				AlertType:    "CONVERSION_FAILED",
				Severity:     systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH,
				Title:        "Conversão falhou",
				Message:      "ffmpeg failed",
				Source:       "vms-convert",
				ResourceType: &resourceType,
				ResourceId:   &resourceID,
				CreatedAt:    timestamppb.New(now),
				UpdatedAt:    timestamppb.New(now),
			},
			Deduplicated: true,
		},
	}
	repo := New(&grpcdbshared.Client{System: client})

	item, deduplicated, err := repo.UpsertAlert(context.Background(), requestcontext.RequestContext{}, alertrepo.UpsertInput{
		AlertType:    "CONVERSION_FAILED",
		Severity:     alertentity.SeverityHigh,
		Title:        "Conversão falhou",
		Message:      "ffmpeg failed",
		Source:       "vms-convert",
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
	if err != nil {
		t.Fatalf("UpsertAlert error: %v", err)
	}
	if client.upsertReq == nil || client.upsertReq.GetAlertType() != "CONVERSION_FAILED" {
		t.Fatalf("request=%+v", client.upsertReq)
	}
	if !deduplicated || item.ID != 9 || item.Severity != alertentity.SeverityHigh {
		t.Fatalf("item=%+v deduplicated=%v", item, deduplicated)
	}
}

func TestRepository_ListAlerts_MapsItems(t *testing.T) {
	severity := alertentity.SeverityCritical
	source := "vms-engine"
	alertType := "CAMERA_OFFLINE"
	client := &fakeSystemAlertClient{
		listResp: &systempb.ListSystemAlertsResponse{
			Items: []*systempb.SystemAlert{
				{Id: 7, AlertType: "DVR_OFFLINE", Severity: systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_MEDIUM},
				nil,
			},
		},
	}
	repo := New(&grpcdbshared.Client{System: client})

	items, err := repo.ListAlerts(context.Background(), requestcontext.RequestContext{}, alertrepo.ListFilter{
		Limit:     10,
		Severity:  &severity,
		Source:    &source,
		AlertType: &alertType,
	})
	if err != nil {
		t.Fatalf("ListAlerts error: %v", err)
	}
	if client.listReq == nil || client.listReq.GetLimit() != 10 {
		t.Fatalf("request=%+v", client.listReq)
	}
	if client.listReq.Severity == nil || *client.listReq.Severity != systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL {
		t.Fatalf("severity=%v", client.listReq.Severity)
	}
	if client.listReq.Source == nil || *client.listReq.Source != "vms-engine" {
		t.Fatalf("source=%v", client.listReq.Source)
	}
	if client.listReq.AlertType == nil || *client.listReq.AlertType != "CAMERA_OFFLINE" {
		t.Fatalf("alert_type=%v", client.listReq.AlertType)
	}
	if len(items) != 1 || items[0].ID != 7 || items[0].Severity != alertentity.SeverityMedium {
		t.Fatalf("items=%+v", items)
	}
}

func TestRepository_AcknowledgeAndResolveAlert_MapResponses(t *testing.T) {
	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	ackBy := uint64(99)
	client := &fakeSystemAlertClient{
		ackResp: &systempb.AcknowledgeSystemAlertResponse{
			Alert:   &systempb.SystemAlert{Id: 1, Acknowledged: true, AcknowledgedAt: timestamppb.New(now)},
			Updated: true,
		},
		resolveResp: &systempb.ResolveSystemAlertResponse{
			Alert:   &systempb.SystemAlert{Id: 1, Resolved: true, ResolvedAt: timestamppb.New(now)},
			Updated: true,
		},
	}
	repo := New(&grpcdbshared.Client{System: client})

	ackItem, ackUpdated, err := repo.AcknowledgeAlert(context.Background(), requestcontext.RequestContext{}, 1, &ackBy)
	if err != nil {
		t.Fatalf("AcknowledgeAlert error: %v", err)
	}
	if client.ackReq == nil || client.ackReq.GetAlertId() != 1 || client.ackReq.GetAcknowledgedBy() != 99 {
		t.Fatalf("request=%+v", client.ackReq)
	}
	if !ackUpdated || !ackItem.Acknowledged || ackItem.AcknowledgedAt == nil {
		t.Fatalf("ackItem=%+v updated=%v", ackItem, ackUpdated)
	}

	resolveItem, resolveUpdated, err := repo.ResolveAlert(context.Background(), requestcontext.RequestContext{}, 1)
	if err != nil {
		t.Fatalf("ResolveAlert error: %v", err)
	}
	if client.resolveReq == nil || client.resolveReq.GetAlertId() != 1 {
		t.Fatalf("request=%+v", client.resolveReq)
	}
	if !resolveUpdated || !resolveItem.Resolved || resolveItem.ResolvedAt == nil {
		t.Fatalf("resolveItem=%+v updated=%v", resolveItem, resolveUpdated)
	}
}

func TestRepository_ListAndMutateEvents_MapResponses(t *testing.T) {
	now := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	severity := alertentity.SeverityHigh
	state := evententity.StateAcknowledged
	source := "vms-engine"
	eventType := "RECORDING_INTERRUPTED"
	client := &fakeSystemAlertClient{
		eventListResp: &systempb.ListSystemEventsResponse{
			Items: []*systempb.SystemEvent{
				{
					Id:             55,
					AlertId:        7,
					EventType:      "RECORDING_INTERRUPTED",
					Severity:       systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH,
					Title:          "Replay interrompido",
					Message:        "falha no engine",
					Source:         "vms-engine",
					State:          systempb.SystemEventState_SYSTEM_EVENT_STATE_ACKNOWLEDGED,
					AcknowledgedAt: timestamppb.New(now),
					CreatedAt:      timestamppb.New(now),
					UpdatedAt:      timestamppb.New(now),
				},
			},
		},
		eventAckResp: &systempb.AcknowledgeSystemEventResponse{
			Event: &systempb.SystemEvent{
				Id:        55,
				AlertId:   7,
				EventType: "RECORDING_INTERRUPTED",
				State:     systempb.SystemEventState_SYSTEM_EVENT_STATE_ACKNOWLEDGED,
				CreatedAt: timestamppb.New(now),
				UpdatedAt: timestamppb.New(now),
			},
			Updated: true,
		},
		eventResolveResp: &systempb.ResolveSystemEventResponse{
			Event: &systempb.SystemEvent{
				Id:         55,
				AlertId:    7,
				EventType:  "RECORDING_INTERRUPTED",
				State:      systempb.SystemEventState_SYSTEM_EVENT_STATE_RESOLVED,
				ResolvedAt: timestamppb.New(now),
				CreatedAt:  timestamppb.New(now),
				UpdatedAt:  timestamppb.New(now),
			},
			Updated: true,
		},
	}
	repo := New(&grpcdbshared.Client{System: client})

	items, err := repo.ListEvents(context.Background(), requestcontext.RequestContext{}, eventrepo.ListFilter{
		State:     &state,
		Severity:  &severity,
		Source:    &source,
		EventType: &eventType,
		Limit:     10,
	})
	if err != nil {
		t.Fatalf("ListEvents error: %v", err)
	}
	if client.eventListReq == nil || client.eventListReq.GetLimit() != 10 {
		t.Fatalf("request=%+v", client.eventListReq)
	}
	if client.eventListReq.State == nil || *client.eventListReq.State != systempb.SystemEventState_SYSTEM_EVENT_STATE_ACKNOWLEDGED {
		t.Fatalf("state=%v", client.eventListReq.State)
	}
	if len(items) != 1 || items[0].ID != 55 || items[0].State != evententity.StateAcknowledged {
		t.Fatalf("items=%+v", items)
	}

	ackBy := uint64(91)
	ackItem, ackUpdated, err := repo.AcknowledgeEvent(context.Background(), requestcontext.RequestContext{}, 55, &ackBy)
	if err != nil {
		t.Fatalf("AcknowledgeEvent error: %v", err)
	}
	if client.eventAckReq == nil || client.eventAckReq.GetEventId() != 55 || client.eventAckReq.GetAcknowledgedBy() != 91 {
		t.Fatalf("request=%+v", client.eventAckReq)
	}
	if !ackUpdated || ackItem.State != evententity.StateAcknowledged {
		t.Fatalf("ackItem=%+v updated=%v", ackItem, ackUpdated)
	}

	resolveItem, resolveUpdated, err := repo.ResolveEvent(context.Background(), requestcontext.RequestContext{}, 55)
	if err != nil {
		t.Fatalf("ResolveEvent error: %v", err)
	}
	if client.eventResolveReq == nil || client.eventResolveReq.GetEventId() != 55 {
		t.Fatalf("request=%+v", client.eventResolveReq)
	}
	if !resolveUpdated || resolveItem.State != evententity.StateResolved || resolveItem.ResolvedAt == nil {
		t.Fatalf("resolveItem=%+v updated=%v", resolveItem, resolveUpdated)
	}
}

func (f *fakeSystemAlertClient) ReportDeviceVideoQuality(_ context.Context, req *systempb.ReportDeviceConnectivityRequest, _ ...grpc.CallOption) (*systempb.ReportDeviceConnectivityResponse, error) {
	f.qualityReq = req
	return &systempb.ReportDeviceConnectivityResponse{}, nil
}
