package app

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/config"
)

func TestRun_Shutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cfg := config.Config{Port: 18080}
	if err := Run(ctx, cfg); err != nil {
		t.Fatalf("Run() err=%v", err)
	}

	// sanity: no deadlock
	_ = time.Now()
}
