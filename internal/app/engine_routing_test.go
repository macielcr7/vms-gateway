package app

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/config"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	sharedmetrics "github.com/macielcr7/vms-gateway/internal/infra/service/shared/metrics"
)

func TestBuildEnginePort_KubernetesDiscoveryDisabledFallsBackToSingle(t *testing.T) {
	enginePort, notifier, directory, closeFn, err := buildEnginePort(context.Background(), config.Config{
		EngineGRPCAddr:               "engine-single:50052",
		EngineRoutingMode:            "kubernetes",
		EngineDiscoveryEnabled:       false,
		EngineRerouteOnConflict:      false,
		GrpcDialTimeoutSeconds:       1,
		EngineRoutingRetryMax:        1,
		EngineNamespace:              "default",
		EngineHeadlessSvc:            "vms-engine-headless",
		EngineDiscoveryResyncSeconds: 1800,
	}, &grpcdbshared.Client{}, nil, sharedmetrics.NewCollector())
	if err != nil {
		t.Fatalf("buildEnginePort() err=%v", err)
	}
	defer func() { _ = closeFn() }()
	if enginePort == nil {
		t.Fatalf("expected engine port")
	}
	if notifier == nil {
		t.Fatalf("expected media conversion config notifier")
	}

	targets, err := directory.ListReady(context.Background())
	if err != nil {
		t.Fatalf("ListReady() err=%v", err)
	}
	if len(targets) != 1 || targets[0].Addr != "engine-single:50052" {
		t.Fatalf("unexpected targets=%+v", targets)
	}
}
