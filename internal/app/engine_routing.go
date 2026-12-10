package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	"github.com/macielcr7/vms-gateway/internal/config"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	k8sendpointslice "github.com/macielcr7/vms-gateway/internal/infra/discovery/k8s/endpointslice"
	singlediscovery "github.com/macielcr7/vms-gateway/internal/infra/discovery/single"
	leasedvrgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/lease/dvr_engine_lease/grpcdb"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	sharedmetrics "github.com/macielcr7/vms-gateway/internal/infra/service/shared/metrics"
	systemconfig "github.com/macielcr7/vms-gateway/internal/infra/service/shared/systemconfig"
	grpcpool "github.com/macielcr7/vms-gateway/internal/infra/service/vms/engine/grpc/pool"
	enginerouter "github.com/macielcr7/vms-gateway/internal/infra/service/vms/engine/router"
)

func buildEnginePort(ctx context.Context, cfg config.Config, dbClient *grpcdbshared.Client, alerts alertrepo.Repository, collector *sharedmetrics.Collector) (interfaces.EnginePort, interfaces.MediaConversionConfigNotifier, routingservice.EngineDirectory, func() error, error) {
	picker, err := routingservice.NewEnginePicker(cfg.EngineRoutingHashVersion)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	pool := grpcpool.New(time.Duration(cfg.GrpcDialTimeoutSeconds)*time.Second, cfg.EngineRPCTimeout)
	closeFn := func() error { return pool.Close() }
	leaseRepo := leasedvrgrpcdb.New(dbClient)
	var conflictTracker *enginerouter.ConflictTracker
	if cfg.EngineConflictAlertEnabled {
		conflictTracker = enginerouter.NewConflictTracker(
			cfg.EngineConflictAlertThreshold,
			time.Duration(cfg.EngineConflictAlertWindowSec)*time.Second,
			time.Duration(cfg.EngineConflictAlertCooldownSec)*time.Second,
		)
	}
	retryMax := 0
	if cfg.EngineRerouteOnConflict {
		retryMax = cfg.EngineRoutingRetryMax
	}
	drainProvider := systemconfig.NewEngineDrainProvider(
		dbClient.System,
		time.Duration(cfg.EngineDrainingConfigCacheSec)*time.Second,
		cfg.EngineDrainingEngineIDs,
		cfg.EngineDrainingPodNames,
	)
	collector.RegisterObservation("engine_drain", func() (bool, time.Duration) {
		status := drainProvider.Status()
		return status.Healthy, status.Age
	})
	newRouter := func(directory routingservice.EngineDirectory) *enginerouter.Router {
		router := enginerouter.New(directory, pool, leaseRepo, alerts, retryMax, collector, conflictTracker)
		router.Picker = picker
		return router
	}

	switch strings.ToLower(strings.TrimSpace(cfg.EngineRoutingMode)) {
	case "", "single":
		var directory routingservice.EngineDirectory = routingservice.WithDynamicDrainingTargets(
			singlediscovery.New(cfg.EngineGRPCAddr),
			drainProvider,
		)
		router := newRouter(directory)
		return router, router, directory, closeFn, nil
	case "kubernetes":
		if !cfg.EngineDiscoveryEnabled {
			var directory routingservice.EngineDirectory = routingservice.WithDynamicDrainingTargets(
				singlediscovery.New(cfg.EngineGRPCAddr),
				drainProvider,
			)
			router := newRouter(directory)
			return router, router, directory, closeFn, nil
		}
		discovery, err := k8sendpointslice.New(
			ctx,
			cfg.EngineNamespace,
			cfg.EngineHeadlessSvc,
			"grpc",
			time.Duration(cfg.EngineDiscoveryResyncSeconds)*time.Second,
		)
		if err != nil {
			_ = closeFn()
			return nil, nil, nil, nil, err
		}
		var directory routingservice.EngineDirectory = discovery
		collector.RegisterObservation("engine_discovery", func() (bool, time.Duration) {
			status := discovery.Status()
			return status.Healthy, status.Age
		})
		collector.RegisterDiscoverySync(func() bool { return discovery.Status().InitialSynced })
		directory = routingservice.WithDynamicDrainingTargets(directory, drainProvider)
		router := newRouter(directory)
		return router, router, directory, closeFn, nil
	default:
		_ = closeFn()
		return nil, nil, nil, nil, fmt.Errorf("unknown ENGINE_ROUTING_MODE: %q", cfg.EngineRoutingMode)
	}
}
