package single

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/service/routing"
)

type StaticDirectory struct {
	snapshot *routing.EngineSnapshot
}

func New(addr string) *StaticDirectory {
	return &StaticDirectory{
		snapshot: routing.NewEngineSnapshot([]routing.EngineTarget{{
			EngineID: "single-engine",
			Addr:     addr,
			PodName:  "single-engine",
		}}),
	}
}

func (d *StaticDirectory) ListReady(context.Context) ([]routing.EngineTarget, error) {
	return d.snapshot.Targets(), nil
}

func (d *StaticDirectory) ReadySnapshot(context.Context) (*routing.EngineSnapshot, error) {
	return d.snapshot, nil
}
