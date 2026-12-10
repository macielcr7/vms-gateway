package system

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	mediaconversionconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/media_conversion_config"
)

func TestMediaConversionConfig_GetUnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetMediaConversionConfig(context.Background(), requestcontext.RequestContext{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestMediaConversionConfig_GetDefaultsToEnabled(t *testing.T) {
	uc := Usecase{Configs: &fakeConfigRepo{}}
	got, err := uc.GetMediaConversionConfig(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("GetMediaConversionConfig error: %v", err)
	}
	if !got.AutoConversionEnabled {
		t.Fatal("expected auto conversion enabled by default")
	}
}

func TestMediaConversionConfig_UpdateStoresBooleanValue(t *testing.T) {
	repo := &fakeConfigRepo{values: map[string]string{}}
	uc := Usecase{Configs: repo}

	got, err := uc.UpdateMediaConversionConfig(context.Background(), requestcontext.RequestContext{}, mediaconversionconfig.Config{
		AutoConversionEnabled: false,
	})
	if err != nil {
		t.Fatalf("UpdateMediaConversionConfig error: %v", err)
	}
	if got.AutoConversionEnabled {
		t.Fatal("expected auto conversion disabled")
	}
	if stored := repo.values[mediaAutoConversionEnabledKey]; stored != "false" {
		t.Fatalf("stored value = %q want false", stored)
	}
}
