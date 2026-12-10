package dvr

import (
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestToOpenAPIDvr_OptionalFields(t *testing.T) {
	created := time.Date(2026, 2, 28, 10, 0, 0, 0, time.FixedZone("X", -3*60*60))

	out := toOpenAPIDvr(dvr.Dvr{
		ID:           1,
		Name:         "DVR",
		IPAddress:    "127.0.0.1",
		Username:     "u",
		Manufacturer: "intelbras",
		Status:       dvr.DvrStatusActive,
		Description:  "desc",
		Port:         37777,
		MaxChannels:  16,
		CreatedAt:    created,
	})

	if out.Id != 1 || out.Name != "DVR" || out.IpAddress != "127.0.0.1" || out.Status != openapi.DvrStatusActive {
		t.Fatalf("unexpected basic fields: %+v", out)
	}
	if out.Manufacturer != dvr.ManufacturerDahua {
		t.Fatalf("manufacturer=%q want %q", out.Manufacturer, dvr.ManufacturerDahua)
	}
	if out.Description == nil || *out.Description != "desc" {
		t.Fatalf("expected description")
	}
	if out.Port == nil || *out.Port != 37777 {
		t.Fatalf("expected port")
	}
	if out.MaxChannels == nil || *out.MaxChannels != 16 {
		t.Fatalf("expected max_channels")
	}
	if out.CreatedAt == nil || out.CreatedAt.Location() != time.UTC {
		t.Fatalf("expected created_at in UTC")
	}
}
