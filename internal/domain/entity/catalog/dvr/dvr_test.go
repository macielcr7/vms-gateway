package dvr

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

func TestNewDvr_Invalid(t *testing.T) {
	_, err := NewDvr("", "invalid-ip", "", "")
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, validation.ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestNewDvr_InvalidWhitespace(t *testing.T) {
	_, err := NewDvr("   ", "   ", "   ", "   ")
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, validation.ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestNewDvr_Ok(t *testing.T) {
	d, err := NewDvr("DVR", "127.0.0.1", "user", "dahua")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Status != DvrStatusActive {
		t.Fatalf("expected default status active")
	}
}

func TestNewDvr_NormalizesIntelbrasAsDahua(t *testing.T) {
	d, err := NewDvr("DVR", "127.0.0.1", "user", "Intelbras")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Manufacturer != ManufacturerDahua {
		t.Fatalf("manufacturer=%q want %q", d.Manufacturer, ManufacturerDahua)
	}
}

func TestNewDvr_InvalidManufacturer(t *testing.T) {
	_, err := NewDvr("DVR", "127.0.0.1", "user", "generic")
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, validation.ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}
