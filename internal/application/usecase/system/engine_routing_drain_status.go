package system

import (
	"context"
	"sort"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	engineroutingstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_status"
)

func (u Usecase) GetEngineRoutingDrainStatus(ctx context.Context, rctx requestcontext.RequestContext) (engineroutingstatus.Snapshot, error) {
	if u.Configs == nil || u.Leases == nil || u.EngineDirectory == nil {
		return engineroutingstatus.Snapshot{}, interfaces.ErrUnavailable
	}

	config, err := u.GetEngineRoutingDrainConfig(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}
	evacuation, evacuationActive, err := u.getEngineRoutingEvacuationState(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}
	completedEvacuation, completedExists, err := u.getEngineRoutingCompletedEvacuationState(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	targets, err := u.EngineDirectory.ListReady(ctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	counts, err := u.Leases.CountActiveDvrLeasesByOwner(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	loadByEngine := make(map[string]int, len(targets))
	countByOwner := make(map[string]int, len(counts))
	engines := make([]engineroutingstatus.Engine, 0, len(targets))
	out := engineroutingstatus.Snapshot{
		DrainingEngineIDs: append([]string(nil), config.DrainingEngineIDs...),
		DrainingPodNames:  append([]string(nil), config.DrainingPodNames...),
	}

	for _, target := range targets {
		engineID := strings.TrimSpace(target.EngineID)
		if engineID == "" {
			continue
		}
		loadByEngine[engineID] = 0
	}

	for _, item := range counts {
		out.TotalActiveDvrLeases += int(item.ActiveDvrCount)
		engineID := normalizeDrainStatusValue(item.OwnerEngineID)
		countByOwner[engineID] += int(item.ActiveDvrCount)
		if _, ok := loadByEngine[engineID]; ok {
			loadByEngine[engineID] += int(item.ActiveDvrCount)
			continue
		}
		out.OrphanActiveDvrLeases += int(item.ActiveDvrCount)
	}

	for _, target := range targets {
		engineID := normalizeDrainStatusValue(target.EngineID)
		if engineID == "" {
			continue
		}

		podName := normalizeDrainStatusValue(target.PodName)
		active := loadByEngine[engineID]
		draining := containsDrainStatusTarget(config.DrainingEngineIDs, engineID) ||
			containsDrainStatusTarget(config.DrainingPodNames, podName)
		safeToStop := draining && active == 0
		if draining {
			out.DrainInProgress = true
		}
		if safeToStop {
			out.EvacuatedEngineIDs = append(out.EvacuatedEngineIDs, engineID)
		}

		engines = append(engines, engineroutingstatus.Engine{
			EngineID:        strings.TrimSpace(target.EngineID),
			PodName:         strings.TrimSpace(target.PodName),
			Addr:            strings.TrimSpace(target.Addr),
			Zone:            strings.TrimSpace(target.Zone),
			Draining:        draining,
			ActiveDvrLeases: active,
			SafeToStop:      safeToStop,
		})
	}

	sort.Slice(engines, func(i, j int) bool {
		if engines[i].ActiveDvrLeases != engines[j].ActiveDvrLeases {
			return engines[i].ActiveDvrLeases > engines[j].ActiveDvrLeases
		}
		return engines[i].EngineID < engines[j].EngineID
	})

	out.ReadyEngines = len(engines)
	out.Engines = engines

	if evacuationActive && (containsDrainStatusTarget(config.DrainingEngineIDs, evacuation.EngineID) || containsDrainStatusTarget(config.DrainingPodNames, evacuation.PodName)) {
		active := evacuation
		active.ReadyForStop = active.ReadyForStopAt != nil
		active.TargetActiveDvrLeases = countByOwner[normalizeDrainStatusValue(evacuation.EngineID)]
		if target, ok := findDrainTarget(engines, evacuation.EngineID, evacuation.PodName); ok {
			active.TargetReady = true
			active.TargetSafeToStop = target.SafeToStop
		}
		active.OwnershipStabilized = !active.TargetReady && active.TargetActiveDvrLeases == 0
		active.StopAllowed, active.FinishAllowed, active.AbortAllowed, active.NextAction, active.BlockingReasons = resolveEvacuationAction(active)
		out.ActiveEvacuation = &active
	}
	if completedExists {
		completed := completedEvacuation
		out.LastCompletedEvacuation = &completed
	}

	if !out.DrainInProgress {
		if candidate := recommendDrainEngine(engines); candidate != nil {
			out.RecommendedDrainEngineID = candidate.EngineID
			out.RecommendedDrainPodName = candidate.PodName
		}
	}

	return out, nil
}

func resolveEvacuationAction(evacuation engineroutingstatus.Evacuation) (bool, bool, bool, string, []string) {
	if !evacuation.TargetReady {
		if evacuation.TargetActiveDvrLeases > 0 {
			return false, false, false, "wait_for_lease_release", []string{"leases_remaining_after_stop"}
		}
		return false, true, false, "finish", []string{}
	}
	if !evacuation.TargetSafeToStop {
		return false, false, true, "wait_for_evacuation", []string{"target_not_safe_to_stop"}
	}
	if !evacuation.ReadyForStop {
		return false, false, true, "mark_ready_for_stop", []string{"ready_for_stop_missing"}
	}
	return true, false, true, "stop_target", []string{}
}

func normalizeDrainStatusValue(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func containsDrainStatusTarget(values []string, candidate string) bool {
	candidate = normalizeDrainStatusValue(candidate)
	if candidate == "" {
		return false
	}
	for _, value := range values {
		if normalizeDrainStatusValue(value) == candidate {
			return true
		}
	}
	return false
}

func recommendDrainEngine(engines []engineroutingstatus.Engine) *engineroutingstatus.Engine {
	if len(engines) < 2 {
		return nil
	}

	for idx := range engines {
		if engines[idx].Draining || engines[idx].ActiveDvrLeases <= 0 {
			continue
		}
		return &engines[idx]
	}
	return nil
}
