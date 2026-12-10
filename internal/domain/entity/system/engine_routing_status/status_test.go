package engine_routing_status

import (
	"testing"
	"time"
)

func TestSnapshot_CarriesOperationalState(t *testing.T) {
	startedAt := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	completedAt := startedAt.Add(5 * time.Minute)

	snapshot := Snapshot{
		DrainingEngineIDs:        []string{"engine-a"},
		DrainingPodNames:         []string{"pod-a"},
		ReadyEngines:             2,
		TotalActiveDvrLeases:     5,
		OrphanActiveDvrLeases:    1,
		DrainInProgress:          true,
		EvacuatedEngineIDs:       []string{"engine-a"},
		RecommendedDrainEngineID: "engine-b",
		RecommendedDrainPodName:  "pod-b",
		Engines: []Engine{
			{EngineID: "engine-a", PodName: "pod-a", Draining: true, ActiveDvrLeases: 0, SafeToStop: true},
		},
		ActiveEvacuation: &Evacuation{
			EngineID:            "engine-a",
			PodName:             "pod-a",
			StartedAt:           &startedAt,
			RequestedBy:         "user:7",
			ReadyForStop:        true,
			ReadyForStopAt:      &startedAt,
			ReadyForStopBy:      "user:7",
			TargetReady:         true,
			TargetSafeToStop:    true,
			OwnershipStabilized: false,
			StopAllowed:         true,
			NextAction:          "stop_target",
		},
		LastCompletedEvacuation: &CompletedEvacuation{
			EngineID:    "engine-z",
			PodName:     "pod-z",
			CompletedAt: &completedAt,
			CompletedBy: "user:9",
		},
	}

	if snapshot.ActiveEvacuation == nil || snapshot.ActiveEvacuation.EngineID != "engine-a" {
		t.Fatalf("ActiveEvacuation=%+v", snapshot.ActiveEvacuation)
	}
	if snapshot.LastCompletedEvacuation == nil || snapshot.LastCompletedEvacuation.EngineID != "engine-z" {
		t.Fatalf("LastCompletedEvacuation=%+v", snapshot.LastCompletedEvacuation)
	}
	if len(snapshot.Engines) != 1 || !snapshot.Engines[0].SafeToStop {
		t.Fatalf("Engines=%+v", snapshot.Engines)
	}
}
