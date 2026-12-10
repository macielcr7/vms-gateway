package system

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	mediaconversionconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/media_conversion_config"
)

const mediaAutoConversionEnabledKey = "media.auto_conversion_enabled"

func (u Usecase) GetMediaConversionConfig(ctx context.Context, rctx requestcontext.RequestContext) (mediaconversionconfig.Config, error) {
	if u.Configs == nil {
		return mediaconversionconfig.Config{}, interfaces.ErrUnavailable
	}

	value, err := u.Configs.GetValue(ctx, rctx, mediaAutoConversionEnabledKey)
	if err != nil && err != interfaces.ErrNotFound {
		return mediaconversionconfig.Config{}, err
	}

	cfg, parseErr := mediaconversionconfig.FromStorage(value)
	if parseErr != nil {
		return mediaconversionconfig.Config{}, parseErr
	}
	return cfg, nil
}

func (u Usecase) UpdateMediaConversionConfig(ctx context.Context, rctx requestcontext.RequestContext, input mediaconversionconfig.Config) (mediaconversionconfig.Config, error) {
	if u.Configs == nil {
		return mediaconversionconfig.Config{}, interfaces.ErrUnavailable
	}

	value, err := u.Configs.SetValue(ctx, rctx, mediaAutoConversionEnabledKey, input.StorageValue())
	if err != nil {
		return mediaconversionconfig.Config{}, err
	}

	cfg, parseErr := mediaconversionconfig.FromStorage(value)
	if parseErr != nil {
		return mediaconversionconfig.Config{}, parseErr
	}
	return cfg, nil
}
