package engineroutingconfig

import "testing"

func TestConfig_NormalizeDeduplicatesAndLowercases(t *testing.T) {
	got := Config{
		DrainingEngineIDs: []string{" Engine-A ", "engine-a", "ENGINE-B"},
		DrainingPodNames:  []string{" Pod-A ", "pod-a", "pod-b"},
	}.Normalize()

	if len(got.DrainingEngineIDs) != 2 || got.DrainingEngineIDs[0] != "engine-a" || got.DrainingEngineIDs[1] != "engine-b" {
		t.Fatalf("DrainingEngineIDs=%v", got.DrainingEngineIDs)
	}
	if len(got.DrainingPodNames) != 2 || got.DrainingPodNames[0] != "pod-a" || got.DrainingPodNames[1] != "pod-b" {
		t.Fatalf("DrainingPodNames=%v", got.DrainingPodNames)
	}
	if got.DrainingEngineIDsCSV() != "engine-a,engine-b" {
		t.Fatalf("DrainingEngineIDsCSV=%q", got.DrainingEngineIDsCSV())
	}
	if got.DrainingPodNamesCSV() != "pod-a,pod-b" {
		t.Fatalf("DrainingPodNamesCSV=%q", got.DrainingPodNamesCSV())
	}
}

func TestFromStorage_NormalizesCSV(t *testing.T) {
	got := FromStorage(" engine-a ,ENGINE-B,engine-a ", " pod-a ,POD-B ")
	if len(got.DrainingEngineIDs) != 2 || got.DrainingEngineIDs[0] != "engine-a" || got.DrainingEngineIDs[1] != "engine-b" {
		t.Fatalf("DrainingEngineIDs=%v", got.DrainingEngineIDs)
	}
	if len(got.DrainingPodNames) != 2 || got.DrainingPodNames[0] != "pod-a" || got.DrainingPodNames[1] != "pod-b" {
		t.Fatalf("DrainingPodNames=%v", got.DrainingPodNames)
	}
}
