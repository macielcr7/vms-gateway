package alert

import (
	"testing"
	"time"

	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
)

func TestToOpenAPISystemAlert(t *testing.T) {
	t.Parallel()

	resourceType := "camera"
	resourceID := uint64(9)
	ackBy := uint64(3)
	ackAt := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	resolvedAt := time.Date(2026, 3, 14, 12, 5, 0, 0, time.UTC)
	item := toOpenAPISystemAlert(alertentity.Alert{
		ID:             7,
		AlertType:      "CAMERA_OFFLINE",
		Severity:       alertentity.SeverityHigh,
		Title:          "Câmera offline",
		Message:        "Sem sinal",
		Source:         "vms-gateway",
		ResourceType:   &resourceType,
		ResourceID:     &resourceID,
		Acknowledged:   true,
		AcknowledgedBy: &ackBy,
		AcknowledgedAt: &ackAt,
		Resolved:       true,
		ResolvedAt:     &resolvedAt,
		CreatedAt:      ackAt,
		UpdatedAt:      resolvedAt,
	})

	if item.Id != 7 || item.ResourceType == nil || *item.ResourceType != "camera" {
		t.Fatalf("item=%+v", item)
	}
	if item.ResourceId == nil || *item.ResourceId != 9 || item.AcknowledgedBy == nil || *item.AcknowledgedBy != 3 {
		t.Fatalf("item=%+v", item)
	}
}
