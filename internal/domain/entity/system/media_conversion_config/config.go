package media_conversion_config

import (
	"fmt"
	"strings"
)

type Config struct {
	AutoConversionEnabled bool
}

func FromStorage(value string) (Config, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "true", "1", "yes", "on":
		return Config{AutoConversionEnabled: true}, nil
	case "false", "0", "no", "off":
		return Config{AutoConversionEnabled: false}, nil
	default:
		return Config{}, fmt.Errorf("invalid media.auto_conversion_enabled: %q", value)
	}
}

func (c Config) StorageValue() string {
	if c.AutoConversionEnabled {
		return "true"
	}
	return "false"
}
