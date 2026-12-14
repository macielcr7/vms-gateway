package systemconfig

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc"
)

type engineDrainSystemClientStub struct {
	systempb.VmsDatabaseSystemServiceClient
	values map[string]string
	err    error
}

func (s engineDrainSystemClientStub) GetSystemConfigValue(_ context.Context, in *systempb.GetSystemConfigValueRequest, _ ...grpc.CallOption) (*systempb.GetSystemConfigValueResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &systempb.GetSystemConfigValueResponse{
		Key:   in.GetKey(),
		Value: s.values[in.GetKey()],
	}, nil
}

func (s engineDrainSystemClientStub) SetSystemConfigValue(context.Context, *systempb.SetSystemConfigValueRequest, ...grpc.CallOption) (*systempb.SetSystemConfigValueResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) UpsertSystemAlert(context.Context, *systempb.UpsertSystemAlertRequest, ...grpc.CallOption) (*systempb.UpsertSystemAlertResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) ListSystemAlerts(context.Context, *systempb.ListSystemAlertsRequest, ...grpc.CallOption) (*systempb.ListSystemAlertsResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) CountSystemAlerts(context.Context, *systempb.CountSystemAlertsRequest, ...grpc.CallOption) (*systempb.CountSystemAlertsResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) ListSystemEvents(context.Context, *systempb.ListSystemEventsRequest, ...grpc.CallOption) (*systempb.ListSystemEventsResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) ListSystemEventAcknowledgements(context.Context, *systempb.ListSystemEventAcknowledgementsRequest, ...grpc.CallOption) (*systempb.ListSystemEventAcknowledgementsResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) ListSystemDeviceHealthEvents(context.Context, *systempb.ListSystemDeviceHealthEventsRequest, ...grpc.CallOption) (*systempb.ListSystemDeviceHealthEventsResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) GetSystemDeviceHealthSnapshots(context.Context, *systempb.GetSystemDeviceHealthSnapshotsRequest, ...grpc.CallOption) (*systempb.GetSystemDeviceHealthSnapshotsResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) AcknowledgeSystemAlert(context.Context, *systempb.AcknowledgeSystemAlertRequest, ...grpc.CallOption) (*systempb.AcknowledgeSystemAlertResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) ResolveSystemAlert(context.Context, *systempb.ResolveSystemAlertRequest, ...grpc.CallOption) (*systempb.ResolveSystemAlertResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) AcknowledgeSystemEvent(context.Context, *systempb.AcknowledgeSystemEventRequest, ...grpc.CallOption) (*systempb.AcknowledgeSystemEventResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) ResolveSystemEvent(context.Context, *systempb.ResolveSystemEventRequest, ...grpc.CallOption) (*systempb.ResolveSystemEventResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) RecordSystemExternalEvent(context.Context, *systempb.RecordSystemExternalEventRequest, ...grpc.CallOption) (*systempb.RecordSystemExternalEventResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) UpsertSystemDeviceHealthSnapshots(context.Context, *systempb.UpsertSystemDeviceHealthSnapshotsRequest, ...grpc.CallOption) (*systempb.UpsertSystemDeviceHealthSnapshotsResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) ListSystemWebhookEndpoints(context.Context, *systempb.ListSystemWebhookEndpointsRequest, ...grpc.CallOption) (*systempb.ListSystemWebhookEndpointsResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) CreateSystemWebhookEndpoint(context.Context, *systempb.CreateSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.CreateSystemWebhookEndpointResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) UpdateSystemWebhookEndpoint(context.Context, *systempb.UpdateSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.UpdateSystemWebhookEndpointResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) DeleteSystemWebhookEndpoint(context.Context, *systempb.DeleteSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.DeleteSystemWebhookEndpointResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) ListSystemWebhookDeliveries(context.Context, *systempb.ListSystemWebhookDeliveriesRequest, ...grpc.CallOption) (*systempb.ListSystemWebhookDeliveriesResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) TestSystemWebhookEndpoint(context.Context, *systempb.TestSystemWebhookEndpointRequest, ...grpc.CallOption) (*systempb.TestSystemWebhookEndpointResponse, error) {
	return nil, errors.New("unexpected")
}
func (s engineDrainSystemClientStub) RetrySystemWebhookDelivery(context.Context, *systempb.RetrySystemWebhookDeliveryRequest, ...grpc.CallOption) (*systempb.RetrySystemWebhookDeliveryResponse, error) {
	return nil, errors.New("unexpected")
}

func TestEngineDrainProviderMergesFallbackAndDynamic(t *testing.T) {
	provider := NewEngineDrainProvider(engineDrainSystemClientStub{
		values: map[string]string{
			engineDrainingEngineIDsKey: "engine-b,engine-c",
			engineDrainingPodNamesKey:  "pod-b",
		},
	}, time.Minute, []string{"engine-a"}, []string{"pod-a"})

	engineIDs, podNames := provider.DrainingTargets(context.Background())
	if len(engineIDs) != 3 || engineIDs[0] != "engine-a" || engineIDs[1] != "engine-b" || engineIDs[2] != "engine-c" {
		t.Fatalf("unexpected engineIDs=%v", engineIDs)
	}
	if len(podNames) != 2 || podNames[0] != "pod-a" || podNames[1] != "pod-b" {
		t.Fatalf("unexpected podNames=%v", podNames)
	}
}

func TestEngineDrainProviderFallsBackOnFetchError(t *testing.T) {
	provider := NewEngineDrainProvider(engineDrainSystemClientStub{err: errors.New("boom")}, time.Minute, []string{"engine-a"}, []string{"pod-a"})
	engineIDs, podNames := provider.DrainingTargets(context.Background())
	if len(engineIDs) != 1 || engineIDs[0] != "engine-a" {
		t.Fatalf("unexpected engineIDs=%v", engineIDs)
	}
	if len(podNames) != 1 || podNames[0] != "pod-a" {
		t.Fatalf("unexpected podNames=%v", podNames)
	}
}

type controlledDrainClient struct {
	systempb.VmsDatabaseSystemServiceClient
	mu           sync.Mutex
	values       map[string]string
	err          error
	calls        int
	started      chan struct{}
	releaseFirst chan struct{}
}

func (s *controlledDrainClient) GetSystemConfigValue(ctx context.Context, in *systempb.GetSystemConfigValueRequest, _ ...grpc.CallOption) (*systempb.GetSystemConfigValueResponse, error) {
	s.mu.Lock()
	s.calls++
	call := s.calls
	value := s.values[in.GetKey()]
	err := s.err
	if call == 1 && s.started != nil {
		close(s.started)
	}
	s.mu.Unlock()

	if call == 1 && s.releaseFirst != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.releaseFirst:
		}
	}
	if err != nil {
		return nil, err
	}
	return &systempb.GetSystemConfigValueResponse{Key: in.GetKey(), Value: value}, nil
}

func TestEngineDrainProviderCoalescesConcurrentRefreshes(t *testing.T) {
	client := &controlledDrainClient{
		values: map[string]string{
			engineDrainingEngineIDsKey: "engine-a",
			engineDrainingPodNamesKey:  "pod-a",
		},
		started:      make(chan struct{}),
		releaseFirst: make(chan struct{}),
	}
	provider := NewEngineDrainProvider(client, time.Minute, nil, nil)
	results := make(chan [2][]string, 2)
	for i := 0; i < 2; i++ {
		go func() {
			engineIDs, podNames := provider.DrainingTargets(context.Background())
			results <- [2][]string{engineIDs, podNames}
		}()
		if i == 0 {
			<-client.started
		}
	}
	time.Sleep(20 * time.Millisecond)
	client.mu.Lock()
	callsBeforeRelease := client.calls
	client.mu.Unlock()
	if callsBeforeRelease != 1 {
		close(client.releaseFirst)
		t.Fatalf("database calls while coalesced refresh was blocked=%d want=1", callsBeforeRelease)
	}
	close(client.releaseFirst)
	for i := 0; i < 2; i++ {
		result := <-results
		if len(result[0]) != 1 || result[0][0] != "engine-a" || len(result[1]) != 1 || result[1][0] != "pod-a" {
			t.Fatalf("result=%v", result)
		}
	}
	client.mu.Lock()
	calls := client.calls
	client.mu.Unlock()
	if calls != 2 {
		t.Fatalf("database calls=%d want=2 for the two keys in one refresh", calls)
	}
}

func TestEngineDrainProviderRetainsLastGoodSnapshotAndReportsFailureAge(t *testing.T) {
	client := &controlledDrainClient{values: map[string]string{
		engineDrainingEngineIDsKey: "engine-live",
		engineDrainingPodNamesKey:  "pod-live",
	}}
	provider := NewEngineDrainProvider(client, time.Second, []string{"fallback-engine"}, []string{"fallback-pod"})
	clockMu := sync.RWMutex{}
	now := time.Unix(1000, 0)
	provider.now = func() time.Time {
		clockMu.RLock()
		defer clockMu.RUnlock()
		return now
	}

	engineIDs, podNames := provider.DrainingTargets(context.Background())
	if len(engineIDs) != 2 || engineIDs[0] != "fallback-engine" || engineIDs[1] != "engine-live" {
		t.Fatalf("initial engine IDs=%v", engineIDs)
	}
	if len(podNames) != 2 || podNames[0] != "fallback-pod" || podNames[1] != "pod-live" {
		t.Fatalf("initial pod names=%v", podNames)
	}
	if status := provider.Status(); !status.Healthy || status.Age != 0 {
		t.Fatalf("initial status=%+v", status)
	}

	client.mu.Lock()
	client.err = errors.New("database unavailable")
	client.mu.Unlock()
	clockMu.Lock()
	now = now.Add(2 * time.Second)
	clockMu.Unlock()
	engineIDs, podNames = provider.DrainingTargets(context.Background())
	if len(engineIDs) != 2 || engineIDs[1] != "engine-live" || len(podNames) != 2 || podNames[1] != "pod-live" {
		t.Fatalf("stale snapshot was not retained: engines=%v pods=%v", engineIDs, podNames)
	}

	deadline := time.Now().Add(time.Second)
	for provider.Status().LastError == "" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	status := provider.Status()
	if status.Healthy || status.LastError == "" || status.Age < 2*time.Second {
		t.Fatalf("failure status=%+v", status)
	}
}

func TestEngineDrainConfigurationParsingIsBounded(t *testing.T) {
	if _, err := parseRoutingCSV(strings.Repeat("x", maxDrainConfigBytes+1)); err == nil {
		t.Fatal("expected oversized drain configuration to fail")
	}
	tooManyTargets := strings.TrimSuffix(strings.Repeat("engine,", maxDrainTargets+1), ",")
	if _, err := parseRoutingCSV(tooManyTargets); err == nil {
		t.Fatal("expected excessive drain target count to fail")
	}
	values := make([]string, maxDrainTargets+50)
	for i := range values {
		values[i] = "engine"
	}
	if got := len(normalizeRoutingList(values)); got > maxDrainTargets {
		t.Fatalf("normalized fallback has %d entries, limit=%d", got, maxDrainTargets)
	}
}

var _ systempb.VmsDatabaseSystemServiceClient = engineDrainSystemClientStub{}
var _ systempb.VmsDatabaseSystemServiceClient = (*controlledDrainClient)(nil)

func (s engineDrainSystemClientStub) ReportDeviceConnectivity(context.Context, *systempb.ReportDeviceConnectivityRequest, ...grpc.CallOption) (*systempb.ReportDeviceConnectivityResponse, error) {
	return &systempb.ReportDeviceConnectivityResponse{}, nil
}

func (s engineDrainSystemClientStub) ReportDeviceVideoQuality(context.Context, *systempb.ReportDeviceConnectivityRequest, ...grpc.CallOption) (*systempb.ReportDeviceConnectivityResponse, error) {
	return &systempb.ReportDeviceConnectivityResponse{}, nil
}
