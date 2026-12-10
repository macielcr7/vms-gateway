package vmsops

import (
	"testing"

	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
)

func TestToEngineDvrRuntime(t *testing.T) {
	in := dvrentity.Dvr{
		ID:           10,
		IPAddress:    "10.10.10.10",
		Port:         37777,
		Username:     "admin",
		Password:     "secret",
		Manufacturer: "dahua",
		Model:        "xvr",
	}

	out := toEngineDvrRuntime(in)

	if out.ID != in.ID || out.IPAddress != in.IPAddress || out.Port != in.Port {
		t.Fatalf("unexpected runtime endpoint: %+v", out)
	}
	if out.Username != in.Username || out.Password != in.Password {
		t.Fatalf("unexpected runtime credentials: %+v", out)
	}
	if out.Manufacturer != in.Manufacturer || out.Model != in.Model {
		t.Fatalf("unexpected runtime vendor: %+v", out)
	}
}
