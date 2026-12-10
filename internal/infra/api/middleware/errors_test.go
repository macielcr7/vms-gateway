package middleware

import (
	"net/http"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

func TestMapError(t *testing.T) {
	if MapError(nil) != nil {
		t.Fatalf("expected nil")
	}
	if MapError(interfaces.ErrNotFound).Status != http.StatusNotFound {
		t.Fatalf("expected 404")
	}
}
