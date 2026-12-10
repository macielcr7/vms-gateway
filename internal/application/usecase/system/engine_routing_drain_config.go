package system

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	engineroutingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_config"
)

const (
	engineRebalanceDrainingEngineIDsKey = "engine.rebalance.draining_engine_ids"
	engineRebalanceDrainingPodNamesKey  = "engine.rebalance.draining_pod_names"
)

func (u Usecase) GetEngineRoutingDrainConfig(ctx context.Context, rctx requestcontext.RequestContext) (engineroutingconfig.Config, error) {
	if u.Configs == nil {
		return engineroutingconfig.Config{}, interfaces.ErrUnavailable
	}

	engineIDsValue, err := u.Configs.GetValue(ctx, rctx, engineRebalanceDrainingEngineIDsKey)
	if err != nil && err != interfaces.ErrNotFound {
		return engineroutingconfig.Config{}, err
	}

	podNamesValue, err := u.Configs.GetValue(ctx, rctx, engineRebalanceDrainingPodNamesKey)
	if err != nil && err != interfaces.ErrNotFound {
		return engineroutingconfig.Config{}, err
	}

	return engineroutingconfig.FromStorage(engineIDsValue, podNamesValue), nil
}

func (u Usecase) UpdateEngineRoutingDrainConfig(ctx context.Context, rctx requestcontext.RequestContext, input engineroutingconfig.Config) (engineroutingconfig.Config, error) {
	if u.Configs == nil {
		return engineroutingconfig.Config{}, interfaces.ErrUnavailable
	}

	current, err := u.GetEngineRoutingDrainConfig(ctx, rctx)
	if err != nil {
		return engineroutingconfig.Config{}, err
	}

	input = input.Normalize()

	engineIDsValue, err := u.Configs.SetValue(ctx, rctx, engineRebalanceDrainingEngineIDsKey, input.DrainingEngineIDsCSV())
	if err != nil {
		return engineroutingconfig.Config{}, err
	}

	podNamesValue, err := u.Configs.SetValue(ctx, rctx, engineRebalanceDrainingPodNamesKey, input.DrainingPodNamesCSV())
	if err != nil {
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceDrainingEngineIDsKey, current.DrainingEngineIDsCSV())
		return engineroutingconfig.Config{}, err
	}

	return engineroutingconfig.FromStorage(engineIDsValue, podNamesValue), nil
}
