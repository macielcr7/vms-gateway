package otel

import (
	"context"
	"testing"
)

func TestEnabled(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "true")
	if !enabled() {
		t.Fatalf("expected enabled")
	}

	t.Setenv("OTEL_ENABLED", "off")
	if enabled() {
		t.Fatalf("expected disabled")
	}
}

func TestSetup_DisabledReturnsNoopShutdown(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "false")

	shutdown, err := Setup(context.Background(), "vms-gateway")
	if err != nil {
		t.Fatalf("Setup error: %v", err)
	}
	if shutdown == nil {
		t.Fatalf("expected shutdown func")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown error: %v", err)
	}
}
