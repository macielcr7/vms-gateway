package system

import (
	"context"
	"testing"

	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
)

type engineDirectoryStub struct{}

func (engineDirectoryStub) ListReady(context.Context) ([]routingservice.EngineTarget, error) {
	return nil, nil
}

func TestUsecase_CarriesDependencies(t *testing.T) {
	uc := Usecase{
		Alerts:          &alertRepoSpy{},
		EngineDirectory: engineDirectoryStub{},
	}

	if uc.Alerts == nil {
		t.Fatalf("expected Alerts dependency")
	}
	if uc.EngineDirectory == nil {
		t.Fatalf("expected EngineDirectory dependency")
	}
}
