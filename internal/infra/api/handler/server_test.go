package handler

import (
	"testing"

	"github.com/macielcr7/vms-gateway/internal/config"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
)

func TestNewServer_ReturnsInstance(t *testing.T) {
	s := New(config.Config{}, shared.Dependencies{})
	if s == nil {
		t.Fatalf("expected server")
	}
}
