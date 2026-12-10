package dvr

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

func TestDvrPatch_NormalizeManufacturerAlias(t *testing.T) {
	manufacturer := "Intelbras"
	patch := DvrPatch{Manufacturer: &manufacturer}

	patch.Normalize()

	if patch.Manufacturer == nil || *patch.Manufacturer != ManufacturerDahua {
		t.Fatalf("manufacturer=%v want %q", patch.Manufacturer, ManufacturerDahua)
	}
}

func TestDvrPatch_ValidateManufacturer(t *testing.T) {
	manufacturer := "generic"
	err := (DvrPatch{Manufacturer: &manufacturer}).Validate()
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, validation.ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}
