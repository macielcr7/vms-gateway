package recordingpolicy

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	DefaultRetentionDays uint32 = 30
	MinRetentionDays     uint32 = 1
	MaxRetentionDays     uint32 = 3650
)

type Config struct {
	RetentionDays uint32
}

func FromStorage(value string) (Config, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return Config{RetentionDays: DefaultRetentionDays}, nil
	}

	parsed, err := strconv.ParseUint(trimmed, 10, 32)
	if err != nil {
		return Config{}, fmt.Errorf("invalid recording.retention_days: %q", value)
	}

	cfg := Config{RetentionDays: uint32(parsed)}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.RetentionDays < MinRetentionDays || c.RetentionDays > MaxRetentionDays {
		return fmt.Errorf("recording.retention_days must be between %d and %d", MinRetentionDays, MaxRetentionDays)
	}
	return nil
}

func (c Config) StorageValue() string {
	return strconv.FormatUint(uint64(c.RetentionDays), 10)
}
