package endpointslice

import (
	"errors"
	"testing"
	"time"

	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestExtractTargets_UsesHostnameAndReadyCondition(t *testing.T) {
	ready := true
	portName := "grpc"
	port := int32(50052)
	slice := &discoveryv1.EndpointSlice{
		ObjectMeta: metav1.ObjectMeta{Name: "vms-engine"},
		Ports: []discoveryv1.EndpointPort{{
			Name: &portName,
			Port: &port,
		}},
		Endpoints: []discoveryv1.Endpoint{
			{
				Hostname:  ptr("vms-engine-0"),
				Addresses: []string{"10.0.0.10"},
				Conditions: discoveryv1.EndpointConditions{
					Ready: &ready,
				},
				TargetRef: &corev1.ObjectReference{Name: "vms-engine-0"},
			},
			{
				Hostname:  ptr("vms-engine-1"),
				Addresses: []string{"10.0.0.11"},
				Conditions: discoveryv1.EndpointConditions{
					Ready: ptr(false),
				},
				TargetRef: &corev1.ObjectReference{Name: "vms-engine-1"},
			},
		},
	}

	targets := extractTargets(slice, "vms", "vms-engine-headless", "grpc", "cluster.local", map[string]struct{}{})
	if len(targets) != 1 {
		t.Fatalf("len(targets)=%d want 1", len(targets))
	}
	if targets[0].EngineID != "vms-engine-0" {
		t.Fatalf("engine_id=%q", targets[0].EngineID)
	}
	if targets[0].Addr != "vms-engine-0.vms-engine-headless.vms.svc.cluster.local:50052" {
		t.Fatalf("addr=%q", targets[0].Addr)
	}
}

func TestDiscoveryStatusDoesNotMarkQuietWatchUnhealthy(t *testing.T) {
	now := time.Unix(1000, 0)
	d := &Discovery{now: func() time.Time { return now }}
	d.markInitialSync()
	now = now.Add(24 * time.Hour)

	status := d.Status()
	if !status.InitialSynced || !status.Healthy {
		t.Fatalf("quiet watch status=%+v", status)
	}
	if status.Age != 24*time.Hour {
		t.Fatalf("observation age=%s want=24h", status.Age)
	}
}

func TestDiscoveryStatusTracksWatchFailureAndRecovery(t *testing.T) {
	now := time.Unix(1000, 0)
	d := &Discovery{now: func() time.Time { return now }}
	d.markInitialSync()
	d.markWatchFailure(errors.New("watch connection reset"))
	failed := d.Status()
	if failed.Healthy || failed.LastError == "" {
		t.Fatalf("failure status=%+v", failed)
	}

	now = now.Add(time.Second)
	d.markWatchObservation()
	recovered := d.Status()
	if !recovered.Healthy || recovered.LastError != "" || recovered.Age != 0 {
		t.Fatalf("recovery status=%+v", recovered)
	}
}

func TestDiscoveryListReadyWaitsForInitialSync(t *testing.T) {
	d := &Discovery{snapshot: routingservice.NewEngineSnapshot([]routingservice.EngineTarget{{EngineID: "engine-a", Addr: "engine-a:50052"}})}
	if _, err := d.ListReady(t.Context()); err == nil {
		t.Fatal("expected initial sync error")
	}
	d.markInitialSync()
	targets, err := d.ListReady(t.Context())
	if err != nil || len(targets) != 1 || targets[0].EngineID != "engine-a" {
		t.Fatalf("ListReady() targets=%v err=%v", targets, err)
	}
}

func ptr[T any](v T) *T { return &v }
