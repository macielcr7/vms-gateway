package shared

import (
	"reflect"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/config"
)

func TestNewContext_SetsFields(t *testing.T) {
	cfg := config.Config{Port: 123}
	deps := Dependencies{}

	ctx := NewContext(cfg, deps)
	if ctx == nil {
		t.Fatalf("expected context")
	}
	if !reflect.DeepEqual(ctx.Cfg, cfg) {
		t.Fatalf("unexpected cfg")
	}
}
