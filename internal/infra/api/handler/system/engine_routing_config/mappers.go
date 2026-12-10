package engine_routing_config

import (
	engineroutingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_config"
	engineroutingstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_status"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIConfig(in engineroutingconfig.Config) openapi.SystemEngineRoutingDrainConfig {
	return openapi.SystemEngineRoutingDrainConfig{
		DrainingEngineIds: in.DrainingEngineIDs,
		DrainingPodNames:  in.DrainingPodNames,
	}
}

func toOpenAPIStatus(in engineroutingstatus.Snapshot) openapi.SystemEngineRoutingDrainStatus {
	engines := make([]openapi.SystemEngineRoutingDrainStatusEngine, 0, len(in.Engines))
	for _, item := range in.Engines {
		engines = append(engines, openapi.SystemEngineRoutingDrainStatusEngine{
			Addr:            item.Addr,
			ActiveDvrLeases: int32(item.ActiveDvrLeases),
			Draining:        item.Draining,
			EngineId:        item.EngineID,
			PodName:         item.PodName,
			SafeToStop:      item.SafeToStop,
			Zone:            item.Zone,
		})
	}

	var activeEvacuation *openapi.SystemEngineRoutingDrainEvacuation
	if in.ActiveEvacuation != nil {
		activeEvacuation = &openapi.SystemEngineRoutingDrainEvacuation{
			AbortAllowed:          in.ActiveEvacuation.AbortAllowed,
			BlockingReasons:       append([]string(nil), in.ActiveEvacuation.BlockingReasons...),
			EngineId:              in.ActiveEvacuation.EngineID,
			FinishAllowed:         in.ActiveEvacuation.FinishAllowed,
			NextAction:            openapi.SystemEngineRoutingDrainEvacuationNextAction(in.ActiveEvacuation.NextAction),
			OwnershipStabilized:   in.ActiveEvacuation.OwnershipStabilized,
			PodName:               in.ActiveEvacuation.PodName,
			RequestedBy:           in.ActiveEvacuation.RequestedBy,
			ReadyForStop:          in.ActiveEvacuation.ReadyForStop,
			StopAllowed:           in.ActiveEvacuation.StopAllowed,
			TargetActiveDvrLeases: int32(in.ActiveEvacuation.TargetActiveDvrLeases),
			TargetReady:           in.ActiveEvacuation.TargetReady,
			TargetSafeToStop:      in.ActiveEvacuation.TargetSafeToStop,
		}
		if in.ActiveEvacuation.StartedAt != nil {
			startedAt := in.ActiveEvacuation.StartedAt.UTC()
			activeEvacuation.StartedAt = &startedAt
		}
		if in.ActiveEvacuation.ReadyForStopAt != nil {
			readyForStopAt := in.ActiveEvacuation.ReadyForStopAt.UTC()
			activeEvacuation.ReadyForStopAt = &readyForStopAt
		}
		if in.ActiveEvacuation.ReadyForStopBy != "" {
			readyForStopBy := in.ActiveEvacuation.ReadyForStopBy
			activeEvacuation.ReadyForStopBy = &readyForStopBy
		}
	}
	var lastCompletedEvacuation *openapi.SystemEngineRoutingDrainCompletedEvacuation
	if in.LastCompletedEvacuation != nil {
		lastCompletedEvacuation = &openapi.SystemEngineRoutingDrainCompletedEvacuation{
			EngineId:    in.LastCompletedEvacuation.EngineID,
			PodName:     in.LastCompletedEvacuation.PodName,
			CompletedBy: in.LastCompletedEvacuation.CompletedBy,
		}
		if in.LastCompletedEvacuation.CompletedAt != nil {
			completedAt := in.LastCompletedEvacuation.CompletedAt.UTC()
			lastCompletedEvacuation.CompletedAt = &completedAt
		}
	}

	return openapi.SystemEngineRoutingDrainStatus{
		ActiveEvacuation:         activeEvacuation,
		DrainInProgress:          in.DrainInProgress,
		DrainingEngineIds:        in.DrainingEngineIDs,
		DrainingPodNames:         in.DrainingPodNames,
		Engines:                  engines,
		EvacuatedEngineIds:       in.EvacuatedEngineIDs,
		LastCompletedEvacuation:  lastCompletedEvacuation,
		OrphanActiveDvrLeases:    int32(in.OrphanActiveDvrLeases),
		ReadyEngines:             int32(in.ReadyEngines),
		RecommendedDrainEngineId: in.RecommendedDrainEngineID,
		RecommendedDrainPodName:  in.RecommendedDrainPodName,
		TotalActiveDvrLeases:     int32(in.TotalActiveDvrLeases),
	}
}
