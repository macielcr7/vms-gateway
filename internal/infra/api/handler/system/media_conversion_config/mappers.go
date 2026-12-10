package media_conversion_config

import (
	mediaconversionconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/media_conversion_config"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIConfig(cfg mediaconversionconfig.Config) openapi.SystemMediaConversionConfig {
	return openapi.SystemMediaConversionConfig{
		AutoConversionEnabled: cfg.AutoConversionEnabled,
	}
}
