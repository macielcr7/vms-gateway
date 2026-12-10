package system

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	engineroutingstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_status"
)

const (
	engineRebalanceEvacuationEngineIDKey       = "engine.rebalance.evacuation_engine_id"
	engineRebalanceEvacuationPodNameKey        = "engine.rebalance.evacuation_pod_name"
	engineRebalanceEvacuationStartedAtKey      = "engine.rebalance.evacuation_started_at"
	engineRebalanceEvacuationRequestedByKey    = "engine.rebalance.evacuation_requested_by"
	engineRebalanceEvacuationReadyForStopAtKey = "engine.rebalance.evacuation_ready_for_stop_at"
	engineRebalanceEvacuationReadyForStopByKey = "engine.rebalance.evacuation_ready_for_stop_by"
	engineRebalanceLastCompletedEngineIDKey    = "engine.rebalance.last_completed_engine_id"
	engineRebalanceLastCompletedPodNameKey     = "engine.rebalance.last_completed_pod_name"
	engineRebalanceLastCompletedAtKey          = "engine.rebalance.last_completed_at"
	engineRebalanceLastCompletedByKey          = "engine.rebalance.last_completed_by"
)

func (u Usecase) getEngineRoutingEvacuationState(ctx context.Context, rctx requestcontext.RequestContext) (engineroutingstatus.Evacuation, bool, error) {
	if u.Configs == nil {
		return engineroutingstatus.Evacuation{}, false, interfaces.ErrUnavailable
	}

	engineID, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceEvacuationEngineIDKey)
	if err != nil {
		return engineroutingstatus.Evacuation{}, false, err
	}
	podName, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceEvacuationPodNameKey)
	if err != nil {
		return engineroutingstatus.Evacuation{}, false, err
	}
	startedAtRaw, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceEvacuationStartedAtKey)
	if err != nil {
		return engineroutingstatus.Evacuation{}, false, err
	}
	requestedBy, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceEvacuationRequestedByKey)
	if err != nil {
		return engineroutingstatus.Evacuation{}, false, err
	}
	readyForStopAtRaw, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceEvacuationReadyForStopAtKey)
	if err != nil {
		return engineroutingstatus.Evacuation{}, false, err
	}
	readyForStopBy, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceEvacuationReadyForStopByKey)
	if err != nil {
		return engineroutingstatus.Evacuation{}, false, err
	}

	engineID = normalizeDrainStatusValue(engineID)
	podName = normalizeDrainStatusValue(podName)
	requestedBy = strings.TrimSpace(requestedBy)
	readyForStopBy = strings.TrimSpace(readyForStopBy)

	if engineID == "" && podName == "" {
		return engineroutingstatus.Evacuation{}, false, nil
	}

	var startedAt *time.Time
	if strings.TrimSpace(startedAtRaw) != "" {
		parsed, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(startedAtRaw))
		if parseErr != nil {
			return engineroutingstatus.Evacuation{}, false, interfaces.ErrUnavailable
		}
		parsed = parsed.UTC()
		startedAt = &parsed
	}
	var readyForStopAt *time.Time
	if strings.TrimSpace(readyForStopAtRaw) != "" {
		parsed, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(readyForStopAtRaw))
		if parseErr != nil {
			return engineroutingstatus.Evacuation{}, false, interfaces.ErrUnavailable
		}
		parsed = parsed.UTC()
		readyForStopAt = &parsed
	}

	return engineroutingstatus.Evacuation{
		EngineID:       engineID,
		PodName:        podName,
		StartedAt:      startedAt,
		RequestedBy:    requestedBy,
		ReadyForStop:   readyForStopAt != nil,
		ReadyForStopAt: readyForStopAt,
		ReadyForStopBy: readyForStopBy,
	}, true, nil
}

func (u Usecase) setEngineRoutingEvacuationState(ctx context.Context, rctx requestcontext.RequestContext, evacuation engineroutingstatus.Evacuation) error {
	if u.Configs == nil {
		return interfaces.ErrUnavailable
	}

	current, currentExists, err := u.getEngineRoutingEvacuationState(ctx, rctx)
	if err != nil && err != interfaces.ErrNotFound {
		return err
	}

	startedAtValue := ""
	if evacuation.StartedAt != nil {
		startedAtValue = evacuation.StartedAt.UTC().Format(time.RFC3339)
	}

	requestedBy := strings.TrimSpace(evacuation.RequestedBy)
	readyForStopAtValue := ""
	if evacuation.ReadyForStopAt != nil {
		readyForStopAtValue = evacuation.ReadyForStopAt.UTC().Format(time.RFC3339)
	}
	readyForStopBy := strings.TrimSpace(evacuation.ReadyForStopBy)

	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationEngineIDKey, normalizeDrainStatusValue(evacuation.EngineID)); err != nil {
		return err
	}
	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationPodNameKey, normalizeDrainStatusValue(evacuation.PodName)); err != nil {
		u.rollbackEngineRoutingEvacuationState(ctx, rctx, current, currentExists)
		return err
	}
	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationStartedAtKey, startedAtValue); err != nil {
		u.rollbackEngineRoutingEvacuationState(ctx, rctx, current, currentExists)
		return err
	}
	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationRequestedByKey, requestedBy); err != nil {
		u.rollbackEngineRoutingEvacuationState(ctx, rctx, current, currentExists)
		return err
	}
	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationReadyForStopAtKey, readyForStopAtValue); err != nil {
		u.rollbackEngineRoutingEvacuationState(ctx, rctx, current, currentExists)
		return err
	}
	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationReadyForStopByKey, readyForStopBy); err != nil {
		u.rollbackEngineRoutingEvacuationState(ctx, rctx, current, currentExists)
		return err
	}

	return nil
}

func (u Usecase) clearEngineRoutingEvacuationState(ctx context.Context, rctx requestcontext.RequestContext) error {
	return u.setEngineRoutingEvacuationState(ctx, rctx, engineroutingstatus.Evacuation{})
}

func (u Usecase) getEngineRoutingCompletedEvacuationState(ctx context.Context, rctx requestcontext.RequestContext) (engineroutingstatus.CompletedEvacuation, bool, error) {
	if u.Configs == nil {
		return engineroutingstatus.CompletedEvacuation{}, false, interfaces.ErrUnavailable
	}

	engineID, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceLastCompletedEngineIDKey)
	if err != nil {
		return engineroutingstatus.CompletedEvacuation{}, false, err
	}
	podName, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceLastCompletedPodNameKey)
	if err != nil {
		return engineroutingstatus.CompletedEvacuation{}, false, err
	}
	completedAtRaw, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceLastCompletedAtKey)
	if err != nil {
		return engineroutingstatus.CompletedEvacuation{}, false, err
	}
	completedBy, err := getOptionalSystemConfigValue(ctx, rctx, u, engineRebalanceLastCompletedByKey)
	if err != nil {
		return engineroutingstatus.CompletedEvacuation{}, false, err
	}

	engineID = normalizeDrainStatusValue(engineID)
	podName = normalizeDrainStatusValue(podName)
	completedBy = strings.TrimSpace(completedBy)
	if engineID == "" && podName == "" {
		return engineroutingstatus.CompletedEvacuation{}, false, nil
	}

	var completedAt *time.Time
	if strings.TrimSpace(completedAtRaw) != "" {
		parsed, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(completedAtRaw))
		if parseErr != nil {
			return engineroutingstatus.CompletedEvacuation{}, false, interfaces.ErrUnavailable
		}
		parsed = parsed.UTC()
		completedAt = &parsed
	}

	return engineroutingstatus.CompletedEvacuation{
		EngineID:    engineID,
		PodName:     podName,
		CompletedAt: completedAt,
		CompletedBy: completedBy,
	}, true, nil
}

func (u Usecase) setEngineRoutingCompletedEvacuationState(ctx context.Context, rctx requestcontext.RequestContext, completed engineroutingstatus.CompletedEvacuation) error {
	if u.Configs == nil {
		return interfaces.ErrUnavailable
	}

	current, currentExists, err := u.getEngineRoutingCompletedEvacuationState(ctx, rctx)
	if err != nil && err != interfaces.ErrNotFound {
		return err
	}

	completedAtValue := ""
	if completed.CompletedAt != nil {
		completedAtValue = completed.CompletedAt.UTC().Format(time.RFC3339)
	}
	completedBy := strings.TrimSpace(completed.CompletedBy)

	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedEngineIDKey, normalizeDrainStatusValue(completed.EngineID)); err != nil {
		return err
	}
	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedPodNameKey, normalizeDrainStatusValue(completed.PodName)); err != nil {
		u.rollbackEngineRoutingCompletedEvacuationState(ctx, rctx, current, currentExists)
		return err
	}
	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedAtKey, completedAtValue); err != nil {
		u.rollbackEngineRoutingCompletedEvacuationState(ctx, rctx, current, currentExists)
		return err
	}
	if _, err := u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedByKey, completedBy); err != nil {
		u.rollbackEngineRoutingCompletedEvacuationState(ctx, rctx, current, currentExists)
		return err
	}

	return nil
}

func (u Usecase) rollbackEngineRoutingCompletedEvacuationState(ctx context.Context, rctx requestcontext.RequestContext, current engineroutingstatus.CompletedEvacuation, currentExists bool) {
	if !currentExists {
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedEngineIDKey, "")
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedPodNameKey, "")
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedAtKey, "")
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedByKey, "")
		return
	}

	completedAtValue := ""
	if current.CompletedAt != nil {
		completedAtValue = current.CompletedAt.UTC().Format(time.RFC3339)
	}
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedEngineIDKey, normalizeDrainStatusValue(current.EngineID))
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedPodNameKey, normalizeDrainStatusValue(current.PodName))
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedAtKey, completedAtValue)
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceLastCompletedByKey, strings.TrimSpace(current.CompletedBy))
}

func (u Usecase) rollbackEngineRoutingEvacuationState(ctx context.Context, rctx requestcontext.RequestContext, current engineroutingstatus.Evacuation, currentExists bool) {
	if !currentExists {
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationEngineIDKey, "")
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationPodNameKey, "")
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationStartedAtKey, "")
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationRequestedByKey, "")
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationReadyForStopAtKey, "")
		_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationReadyForStopByKey, "")
		return
	}

	startedAtValue := ""
	if current.StartedAt != nil {
		startedAtValue = current.StartedAt.UTC().Format(time.RFC3339)
	}
	readyForStopAtValue := ""
	if current.ReadyForStopAt != nil {
		readyForStopAtValue = current.ReadyForStopAt.UTC().Format(time.RFC3339)
	}
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationEngineIDKey, normalizeDrainStatusValue(current.EngineID))
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationPodNameKey, normalizeDrainStatusValue(current.PodName))
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationStartedAtKey, startedAtValue)
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationRequestedByKey, strings.TrimSpace(current.RequestedBy))
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationReadyForStopAtKey, readyForStopAtValue)
	_, _ = u.Configs.SetValue(ctx, rctx, engineRebalanceEvacuationReadyForStopByKey, strings.TrimSpace(current.ReadyForStopBy))
}

func getOptionalSystemConfigValue(ctx context.Context, rctx requestcontext.RequestContext, u Usecase, key string) (string, error) {
	value, err := u.Configs.GetValue(ctx, rctx, key)
	if err != nil {
		if err == interfaces.ErrNotFound {
			return "", nil
		}
		return "", err
	}
	return value, nil
}

func buildEngineRoutingRequestedBy(rctx requestcontext.RequestContext) string {
	if rctx.UserID != 0 {
		return "user:" + strconv.FormatUint(rctx.UserID, 10)
	}
	if source := strings.TrimSpace(rctx.SourceService); source != "" {
		return source
	}
	return "unknown"
}
