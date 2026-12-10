package system

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	engineroutingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_config"
)

func TestEngineRoutingDrainConfig_GetUnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetEngineRoutingDrainConfig(context.Background(), requestcontext.RequestContext{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestEngineRoutingDrainConfig_UpdateRollsBackEngineIDsOnSecondFailure(t *testing.T) {
	repo := &fakeConfigRepo{
		values: map[string]string{
			engineRebalanceDrainingEngineIDsKey: "engine-a",
			engineRebalanceDrainingPodNamesKey:  "pod-a",
		},
		setErrByKey: map[string]error{
			engineRebalanceDrainingPodNamesKey: interfaces.ErrUnavailable,
		},
	}
	uc := Usecase{Configs: repo}

	_, err := uc.UpdateEngineRoutingDrainConfig(context.Background(), requestcontext.RequestContext{}, engineroutingconfig.Config{
		DrainingEngineIDs: []string{"engine-b"},
		DrainingPodNames:  []string{"pod-b"},
	})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
	if got := repo.values[engineRebalanceDrainingEngineIDsKey]; got != "engine-a" {
		t.Fatalf("expected rollback, got %q", got)
	}
}

func TestEngineRoutingDrainConfig_UpdateNormalizesAndStores(t *testing.T) {
	repo := &fakeConfigRepo{values: map[string]string{}}
	uc := Usecase{Configs: repo}

	got, err := uc.UpdateEngineRoutingDrainConfig(context.Background(), requestcontext.RequestContext{}, engineroutingconfig.Config{
		DrainingEngineIDs: []string{" Engine-A ", "engine-a", "ENGINE-b"},
		DrainingPodNames:  []string{" Pod-A ", "pod-b", "pod-a"},
	})
	if err != nil {
		t.Fatalf("UpdateEngineRoutingDrainConfig error: %v", err)
	}
	if len(got.DrainingEngineIDs) != 2 || got.DrainingEngineIDs[0] != "engine-a" || got.DrainingEngineIDs[1] != "engine-b" {
		t.Fatalf("unexpected engine ids: %#v", got.DrainingEngineIDs)
	}
	if len(got.DrainingPodNames) != 2 || got.DrainingPodNames[0] != "pod-a" || got.DrainingPodNames[1] != "pod-b" {
		t.Fatalf("unexpected pod names: %#v", got.DrainingPodNames)
	}
	if stored := repo.values[engineRebalanceDrainingEngineIDsKey]; stored != "engine-a,engine-b" {
		t.Fatalf("unexpected stored engine ids: %q", stored)
	}
	if stored := repo.values[engineRebalanceDrainingPodNamesKey]; stored != "pod-a,pod-b" {
		t.Fatalf("unexpected stored pod names: %q", stored)
	}
}
