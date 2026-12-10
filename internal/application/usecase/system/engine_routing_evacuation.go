package system

import (
	"context"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	engineroutingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_config"
	engineroutingstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_status"
)

type StartEngineRoutingEvacuationInput struct {
	EngineID string
	PodName  string
}

type FinishEngineRoutingEvacuationInput struct {
	EngineID string
	PodName  string
}

type MarkEngineRoutingEvacuationReadyForStopInput struct {
	EngineID string
	PodName  string
}

type AbortEngineRoutingEvacuationInput struct {
	EngineID string
	PodName  string
}

type AdvanceEngineRoutingEvacuationInput struct {
	EngineID string
	PodName  string
}

type AdvanceEngineRoutingEvacuationOutput struct {
	Status         engineroutingstatus.Snapshot
	ExecutedAction string
}

func (u Usecase) StartEngineRoutingEvacuation(ctx context.Context, rctx requestcontext.RequestContext, input StartEngineRoutingEvacuationInput) (engineroutingstatus.Snapshot, error) {
	status, err := u.GetEngineRoutingDrainStatus(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	engineID := normalizeDrainStatusValue(input.EngineID)
	podName := normalizeDrainStatusValue(input.PodName)
	if engineID == "" && podName == "" {
		engineID = normalizeDrainStatusValue(status.RecommendedDrainEngineID)
		podName = normalizeDrainStatusValue(status.RecommendedDrainPodName)
		if engineID == "" && podName == "" {
			return engineroutingstatus.Snapshot{}, interfaces.ErrInvalidArgument
		}
	}

	target, ok := findDrainTarget(status.Engines, engineID, podName)
	if !ok {
		return engineroutingstatus.Snapshot{}, interfaces.ErrNotFound
	}
	if status.ActiveEvacuation != nil {
		activeEngineID := normalizeDrainStatusValue(status.ActiveEvacuation.EngineID)
		activePodName := normalizeDrainStatusValue(status.ActiveEvacuation.PodName)
		targetEngineID := normalizeDrainStatusValue(target.EngineID)
		targetPodName := normalizeDrainStatusValue(target.PodName)
		if activeEngineID != targetEngineID || activePodName != targetPodName {
			return engineroutingstatus.Snapshot{}, interfaces.ErrInvalidArgument
		}
	}

	config, err := u.UpdateEngineRoutingDrainConfig(ctx, rctx, engineroutingconfig.Config{
		DrainingEngineIDs: append(status.DrainingEngineIDs, target.EngineID),
		DrainingPodNames:  append(status.DrainingPodNames, target.PodName),
	})
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}
	now := time.Now().UTC()
	if status.ActiveEvacuation != nil && status.ActiveEvacuation.StartedAt != nil {
		now = status.ActiveEvacuation.StartedAt.UTC()
	}
	if err := u.setEngineRoutingEvacuationState(ctx, rctx, engineroutingstatus.Evacuation{
		EngineID:    target.EngineID,
		PodName:     target.PodName,
		StartedAt:   &now,
		RequestedBy: buildEngineRoutingRequestedBy(rctx),
	}); err != nil {
		_, _ = u.UpdateEngineRoutingDrainConfig(ctx, rctx, engineroutingconfig.Config{
			DrainingEngineIDs: status.DrainingEngineIDs,
			DrainingPodNames:  status.DrainingPodNames,
		})
		return engineroutingstatus.Snapshot{}, err
	}

	_ = config
	return u.GetEngineRoutingDrainStatus(ctx, rctx)
}

func (u Usecase) FinishEngineRoutingEvacuation(ctx context.Context, rctx requestcontext.RequestContext, input FinishEngineRoutingEvacuationInput) (engineroutingstatus.Snapshot, error) {
	status, err := u.GetEngineRoutingDrainStatus(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	config, err := u.GetEngineRoutingDrainConfig(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	engineID := normalizeDrainStatusValue(input.EngineID)
	podName := normalizeDrainStatusValue(input.PodName)

	targetEngineID, targetPodName, err := selectFinishCandidate(status, config, engineID, podName)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	updatedConfig, err := u.UpdateEngineRoutingDrainConfig(ctx, rctx, engineroutingconfig.Config{
		DrainingEngineIDs: removeDrainStatusTarget(config.DrainingEngineIDs, targetEngineID),
		DrainingPodNames:  removeDrainStatusTarget(config.DrainingPodNames, targetPodName),
	})
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}
	if err := u.clearEngineRoutingEvacuationState(ctx, rctx); err != nil {
		_, _ = u.UpdateEngineRoutingDrainConfig(ctx, rctx, config)
		return engineroutingstatus.Snapshot{}, err
	}
	completedAt := time.Now().UTC()
	completedBy := buildEngineRoutingRequestedBy(rctx)
	if status.ActiveEvacuation != nil && strings.TrimSpace(status.ActiveEvacuation.RequestedBy) != "" && completedBy == "unknown" {
		completedBy = strings.TrimSpace(status.ActiveEvacuation.RequestedBy)
	}
	if err := u.setEngineRoutingCompletedEvacuationState(ctx, rctx, engineroutingstatus.CompletedEvacuation{
		EngineID:    targetEngineID,
		PodName:     targetPodName,
		CompletedAt: &completedAt,
		CompletedBy: completedBy,
	}); err != nil {
		if status.ActiveEvacuation != nil {
			_ = u.setEngineRoutingEvacuationState(ctx, rctx, *status.ActiveEvacuation)
		}
		_, _ = u.UpdateEngineRoutingDrainConfig(ctx, rctx, config)
		return engineroutingstatus.Snapshot{}, err
	}

	_ = updatedConfig
	return u.GetEngineRoutingDrainStatus(ctx, rctx)
}

func (u Usecase) AdvanceEngineRoutingEvacuation(ctx context.Context, rctx requestcontext.RequestContext, input AdvanceEngineRoutingEvacuationInput) (AdvanceEngineRoutingEvacuationOutput, error) {
	status, err := u.GetEngineRoutingDrainStatus(ctx, rctx)
	if err != nil {
		return AdvanceEngineRoutingEvacuationOutput{}, err
	}
	if status.ActiveEvacuation == nil {
		return AdvanceEngineRoutingEvacuationOutput{}, interfaces.ErrNotFound
	}
	if err := validateActiveEvacuationTarget(status.ActiveEvacuation, input.EngineID, input.PodName); err != nil {
		return AdvanceEngineRoutingEvacuationOutput{}, err
	}

	switch status.ActiveEvacuation.NextAction {
	case "mark_ready_for_stop":
		updated, err := u.MarkEngineRoutingEvacuationReadyForStop(ctx, rctx, MarkEngineRoutingEvacuationReadyForStopInput{
			EngineID: status.ActiveEvacuation.EngineID,
			PodName:  status.ActiveEvacuation.PodName,
		})
		if err != nil {
			return AdvanceEngineRoutingEvacuationOutput{}, err
		}
		return AdvanceEngineRoutingEvacuationOutput{
			Status:         updated,
			ExecutedAction: "mark_ready_for_stop",
		}, nil
	case "finish":
		updated, err := u.FinishEngineRoutingEvacuation(ctx, rctx, FinishEngineRoutingEvacuationInput{
			EngineID: status.ActiveEvacuation.EngineID,
			PodName:  status.ActiveEvacuation.PodName,
		})
		if err != nil {
			return AdvanceEngineRoutingEvacuationOutput{}, err
		}
		return AdvanceEngineRoutingEvacuationOutput{
			Status:         updated,
			ExecutedAction: "finish",
		}, nil
	default:
		return AdvanceEngineRoutingEvacuationOutput{
			Status:         status,
			ExecutedAction: "noop",
		}, nil
	}
}

func (u Usecase) MarkEngineRoutingEvacuationReadyForStop(ctx context.Context, rctx requestcontext.RequestContext, input MarkEngineRoutingEvacuationReadyForStopInput) (engineroutingstatus.Snapshot, error) {
	status, err := u.GetEngineRoutingDrainStatus(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}
	if status.ActiveEvacuation == nil {
		return engineroutingstatus.Snapshot{}, interfaces.ErrNotFound
	}

	if err := validateActiveEvacuationTarget(status.ActiveEvacuation, input.EngineID, input.PodName); err != nil {
		return engineroutingstatus.Snapshot{}, err
	}
	if !status.ActiveEvacuation.TargetReady || !status.ActiveEvacuation.TargetSafeToStop {
		return engineroutingstatus.Snapshot{}, interfaces.ErrInvalidArgument
	}
	if status.ActiveEvacuation.ReadyForStopAt != nil {
		return status, nil
	}

	readyAt := time.Now().UTC()
	evacuation := *status.ActiveEvacuation
	evacuation.ReadyForStop = true
	evacuation.ReadyForStopAt = &readyAt
	evacuation.ReadyForStopBy = buildEngineRoutingRequestedBy(rctx)

	if err := u.setEngineRoutingEvacuationState(ctx, rctx, evacuation); err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	return u.GetEngineRoutingDrainStatus(ctx, rctx)
}

func (u Usecase) AbortEngineRoutingEvacuation(ctx context.Context, rctx requestcontext.RequestContext, input AbortEngineRoutingEvacuationInput) (engineroutingstatus.Snapshot, error) {
	status, err := u.GetEngineRoutingDrainStatus(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}
	if status.ActiveEvacuation == nil {
		return engineroutingstatus.Snapshot{}, interfaces.ErrNotFound
	}
	if !status.ActiveEvacuation.TargetReady {
		return engineroutingstatus.Snapshot{}, interfaces.ErrInvalidArgument
	}

	if err := validateActiveEvacuationTarget(status.ActiveEvacuation, input.EngineID, input.PodName); err != nil {
		return engineroutingstatus.Snapshot{}, interfaces.ErrInvalidArgument
	}
	activeEngineID := normalizeDrainStatusValue(status.ActiveEvacuation.EngineID)
	activePodName := normalizeDrainStatusValue(status.ActiveEvacuation.PodName)

	config, err := u.GetEngineRoutingDrainConfig(ctx, rctx)
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}

	updatedConfig, err := u.UpdateEngineRoutingDrainConfig(ctx, rctx, engineroutingconfig.Config{
		DrainingEngineIDs: removeDrainStatusTarget(config.DrainingEngineIDs, activeEngineID),
		DrainingPodNames:  removeDrainStatusTarget(config.DrainingPodNames, activePodName),
	})
	if err != nil {
		return engineroutingstatus.Snapshot{}, err
	}
	if err := u.clearEngineRoutingEvacuationState(ctx, rctx); err != nil {
		_, _ = u.UpdateEngineRoutingDrainConfig(ctx, rctx, config)
		return engineroutingstatus.Snapshot{}, err
	}

	_ = updatedConfig
	return u.GetEngineRoutingDrainStatus(ctx, rctx)
}

func findDrainTarget(engines []engineroutingstatus.Engine, engineID string, podName string) (engineroutingstatus.Engine, bool) {
	engineID = normalizeDrainStatusValue(engineID)
	podName = normalizeDrainStatusValue(podName)

	for _, item := range engines {
		itemEngineID := normalizeDrainStatusValue(item.EngineID)
		itemPodName := normalizeDrainStatusValue(item.PodName)
		switch {
		case engineID != "" && podName != "":
			if itemEngineID == engineID && itemPodName == podName {
				return item, true
			}
		case engineID != "":
			if itemEngineID == engineID {
				return item, true
			}
		case podName != "":
			if itemPodName == podName {
				return item, true
			}
		}
	}
	return engineroutingstatus.Engine{}, false
}

func validateActiveEvacuationTarget(active *engineroutingstatus.Evacuation, engineID string, podName string) error {
	if active == nil {
		return interfaces.ErrNotFound
	}
	activeEngineID := normalizeDrainStatusValue(active.EngineID)
	activePodName := normalizeDrainStatusValue(active.PodName)
	engineID = normalizeDrainStatusValue(engineID)
	podName = normalizeDrainStatusValue(podName)

	if engineID != "" && engineID != activeEngineID {
		return interfaces.ErrInvalidArgument
	}
	if podName != "" && podName != activePodName {
		return interfaces.ErrInvalidArgument
	}
	return nil
}

func selectFinishCandidate(status engineroutingstatus.Snapshot, config engineroutingconfig.Config, engineID string, podName string) (string, string, error) {
	if target, ok := findDrainTarget(status.Engines, engineID, podName); ok {
		if !target.Draining || !target.SafeToStop {
			return "", "", interfaces.ErrInvalidArgument
		}
		if status.ActiveEvacuation != nil {
			targetEngineID := normalizeDrainStatusValue(target.EngineID)
			targetPodName := normalizeDrainStatusValue(target.PodName)
			activeEngineID := normalizeDrainStatusValue(status.ActiveEvacuation.EngineID)
			activePodName := normalizeDrainStatusValue(status.ActiveEvacuation.PodName)
			if activeEngineID != targetEngineID || activePodName != targetPodName {
				return "", "", interfaces.ErrInvalidArgument
			}
			if !status.ActiveEvacuation.ReadyForStop {
				return "", "", interfaces.ErrInvalidArgument
			}
		}
		return "", "", interfaces.ErrInvalidArgument
	}

	if status.ActiveEvacuation != nil {
		activeEngineID := normalizeDrainStatusValue(status.ActiveEvacuation.EngineID)
		activePodName := normalizeDrainStatusValue(status.ActiveEvacuation.PodName)
		if (engineID == "" || engineID == activeEngineID) && (podName == "" || podName == activePodName) {
			if !status.ActiveEvacuation.OwnershipStabilized {
				return "", "", interfaces.ErrInvalidArgument
			}
		}
	}

	if engineID != "" && !containsDrainStatusTarget(config.DrainingEngineIDs, engineID) {
		return "", "", interfaces.ErrNotFound
	}
	if podName != "" && !containsDrainStatusTarget(config.DrainingPodNames, podName) {
		return "", "", interfaces.ErrNotFound
	}

	switch {
	case engineID != "" && podName != "":
		return engineID, podName, nil
	case engineID != "":
		if len(config.DrainingEngineIDs) == 1 {
			if len(config.DrainingPodNames) <= 1 {
				return engineID, firstDrainStatusTarget(config.DrainingPodNames), nil
			}
			return "", "", interfaces.ErrInvalidArgument
		}
		return "", "", interfaces.ErrInvalidArgument
	case podName != "":
		if len(config.DrainingPodNames) == 1 {
			if len(config.DrainingEngineIDs) <= 1 {
				return firstDrainStatusTarget(config.DrainingEngineIDs), podName, nil
			}
			return "", "", interfaces.ErrInvalidArgument
		}
		return "", "", interfaces.ErrInvalidArgument
	default:
		if len(config.DrainingEngineIDs) == 1 && len(config.DrainingPodNames) <= 1 {
			engineID = firstDrainStatusTarget(config.DrainingEngineIDs)
			podName = firstDrainStatusTarget(config.DrainingPodNames)
		} else if len(config.DrainingPodNames) == 1 && len(config.DrainingEngineIDs) == 0 {
			engineID = ""
			podName = firstDrainStatusTarget(config.DrainingPodNames)
		} else {
			return "", "", interfaces.ErrInvalidArgument
		}
	}

	if target, ok := findDrainTarget(status.Engines, engineID, podName); ok && target.Draining {
		return "", "", interfaces.ErrInvalidArgument
	}

	return engineID, podName, nil
}

func removeDrainStatusTarget(values []string, candidate string) []string {
	candidate = normalizeDrainStatusValue(candidate)
	if candidate == "" {
		return append([]string(nil), values...)
	}

	out := make([]string, 0, len(values))
	for _, value := range values {
		if normalizeDrainStatusValue(value) == candidate {
			continue
		}
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func firstDrainStatusTarget(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return normalizeDrainStatusValue(values[0])
}
