package system

import (
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	engineroutingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_config"
	engineroutingstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_status"
)

func TestFindDrainTarget_MatchesByNormalizedEngineOrPod(t *testing.T) {
	engines := []engineroutingstatus.Engine{
		{EngineID: "engine-a", PodName: "pod-a"},
		{EngineID: "engine-b", PodName: "pod-b"},
	}

	got, ok := findDrainTarget(engines, " ENGINE-B ", "")
	if !ok || got.EngineID != "engine-b" {
		t.Fatalf("engine lookup got=%+v ok=%v", got, ok)
	}

	got, ok = findDrainTarget(engines, "", " POD-A ")
	if !ok || got.PodName != "pod-a" {
		t.Fatalf("pod lookup got=%+v ok=%v", got, ok)
	}
}

func TestValidateActiveEvacuationTarget_RejectsMismatch(t *testing.T) {
	active := &engineroutingstatus.Evacuation{EngineID: "engine-a", PodName: "pod-a"}

	if err := validateActiveEvacuationTarget(active, " engine-a ", " pod-a "); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	if err := validateActiveEvacuationTarget(active, "engine-b", ""); err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
	if err := validateActiveEvacuationTarget(nil, "", ""); err != interfaces.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestSelectFinishCandidate_UsesStoppedTargetWhenOwnershipStabilized(t *testing.T) {
	status := engineroutingstatus.Snapshot{
		ActiveEvacuation: &engineroutingstatus.Evacuation{
			EngineID:            "engine-b",
			PodName:             "pod-b",
			OwnershipStabilized: true,
		},
	}
	config := engineroutingconfig.Config{
		DrainingEngineIDs: []string{"engine-b"},
		DrainingPodNames:  []string{"pod-b"},
	}

	engineID, podName, err := selectFinishCandidate(status, config, "", "")
	if err != nil {
		t.Fatalf("selectFinishCandidate error: %v", err)
	}
	if engineID != "engine-b" || podName != "pod-b" {
		t.Fatalf("engineID=%q podName=%q", engineID, podName)
	}
}

func TestRemoveDrainStatusTarget_NormalizesCandidate(t *testing.T) {
	got := removeDrainStatusTarget([]string{" Engine-A ", "engine-b"}, "engine-a")
	if len(got) != 1 || got[0] != "engine-b" {
		t.Fatalf("got=%v", got)
	}
}
