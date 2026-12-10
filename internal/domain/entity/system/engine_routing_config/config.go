package engineroutingconfig

import (
	"strings"
)

type Config struct {
	DrainingEngineIDs []string
	DrainingPodNames  []string
}

func (c Config) Normalize() Config {
	c.DrainingEngineIDs = normalizeList(c.DrainingEngineIDs)
	c.DrainingPodNames = normalizeList(c.DrainingPodNames)
	return c
}

func (c Config) DrainingEngineIDsCSV() string {
	return strings.Join(c.Normalize().DrainingEngineIDs, ",")
}

func (c Config) DrainingPodNamesCSV() string {
	return strings.Join(c.Normalize().DrainingPodNames, ",")
}

func FromStorage(engineIDsCSV string, podNamesCSV string) Config {
	return Config{
		DrainingEngineIDs: normalizeCSV(engineIDsCSV),
		DrainingPodNames:  normalizeCSV(podNamesCSV),
	}
}

func normalizeCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return normalizeList(strings.Split(value, ","))
}

func normalizeList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		normalized := strings.ToLower(strings.TrimSpace(value))
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
