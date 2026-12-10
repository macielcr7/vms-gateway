package engine_routing_config

import (
	"testing"
	"time"

	engineroutingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_config"
	engineroutingstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_status"
)

func TestToOpenAPIConfig_MapsLists(t *testing.T) {
	got := toOpenAPIConfig(engineroutingconfig.Config{
		DrainingEngineIDs: []string{"engine-a"},
		DrainingPodNames:  []string{"pod-a"},
	})
	if len(got.DrainingEngineIds) != 1 || got.DrainingEngineIds[0] != "engine-a" {
		t.Fatalf("got=%+v", got)
	}
	if len(got.DrainingPodNames) != 1 || got.DrainingPodNames[0] != "pod-a" {
		t.Fatalf("got=%+v", got)
	}
}

func TestToOpenAPIStatus_MapsEvacuationAndHistory(t *testing.T) {
	startedAt := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	readyForStopAt := startedAt.Add(5 * time.Minute)
	completedAt := startedAt.Add(10 * time.Minute)

	got := toOpenAPIStatus(engineroutingstatus.Snapshot{
		DrainingEngineIDs:        []string{"engine-a"},
		DrainingPodNames:         []string{"pod-a"},
		ReadyEngines:             2,
		TotalActiveDvrLeases:     6,
		OrphanActiveDvrLeases:    1,
		DrainInProgress:          true,
		EvacuatedEngineIDs:       []string{"engine-z"},
		RecommendedDrainEngineID: "engine-a",
		RecommendedDrainPodName:  "pod-a",
		Engines: []engineroutingstatus.Engine{{
			EngineID:        "engine-a",
			PodName:         "pod-a",
			Addr:            "engine-a:50052",
			Zone:            "zone-a",
			Draining:        true,
			ActiveDvrLeases: 3,
			SafeToStop:      false,
		}},
		ActiveEvacuation: &engineroutingstatus.Evacuation{
			EngineID:              "engine-a",
			PodName:               "pod-a",
			StartedAt:             &startedAt,
			RequestedBy:           "operator-1",
			ReadyForStop:          true,
			ReadyForStopAt:        &readyForStopAt,
			ReadyForStopBy:        "operator-1",
			TargetReady:           true,
			TargetSafeToStop:      false,
			TargetActiveDvrLeases: 2,
			OwnershipStabilized:   false,
			AbortAllowed:          true,
			BlockingReasons:       []string{"leases_remaining_after_stop"},
			StopAllowed:           true,
			FinishAllowed:         false,
			NextAction:            "stop_target",
		},
		LastCompletedEvacuation: &engineroutingstatus.CompletedEvacuation{
			EngineID:    "engine-old",
			PodName:     "pod-old",
			CompletedAt: &completedAt,
			CompletedBy: "operator-2",
		},
	})
	if len(got.Engines) != 1 || got.Engines[0].EngineId != "engine-a" {
		t.Fatalf("got=%+v", got)
	}
	if got.ActiveEvacuation == nil || got.ActiveEvacuation.EngineId != "engine-a" || got.ActiveEvacuation.NextAction != "stop_target" {
		t.Fatalf("got=%+v", got)
	}
	if got.LastCompletedEvacuation == nil || got.LastCompletedEvacuation.EngineId != "engine-old" {
		t.Fatalf("got=%+v", got)
	}
}
