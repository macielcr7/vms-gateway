package recording_profile

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

type Profile struct {
	ID            uint64
	Name          string
	Description   string
	Enabled       bool
	Status        string
	RetentionDays uint32
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
	CreatedBy     uint64
	UpdatedBy     uint64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Params struct {
	Name          string
	Description   string
	Enabled       bool
	Status        string
	RetentionDays uint32
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
}

type storageProfile struct {
	ID            uint64   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description,omitempty"`
	Enabled       bool     `json:"enabled"`
	Status        string   `json:"status"`
	RetentionDays uint32   `json:"retention_days,omitempty"`
	StartTime     string   `json:"start_time"`
	EndTime       string   `json:"end_time"`
	DaysOfWeek    []uint32 `json:"days_of_week"`
	CreatedBy     uint64   `json:"created_by,omitempty"`
	UpdatedBy     uint64   `json:"updated_by,omitempty"`
	CreatedAt     string   `json:"created_at,omitempty"`
	UpdatedAt     string   `json:"updated_at,omitempty"`
}

func NewParams(in Params) (Params, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.StartTime = normalizeClock(in.StartTime)
	in.EndTime = normalizeClock(in.EndTime)
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	in.DaysOfWeek = normalizeDays(in.DaysOfWeek)

	if in.Name == "" {
		return Params{}, fmt.Errorf("name is required")
	}
	if len(in.Name) > 100 {
		return Params{}, fmt.Errorf("name is invalid")
	}
	if len(in.Description) > 255 {
		return Params{}, fmt.Errorf("description is invalid")
	}
	if in.RetentionDays > 3650 {
		return Params{}, fmt.Errorf("retention_days is invalid")
	}
	if _, err := time.Parse("15:04:05", in.StartTime); err != nil {
		return Params{}, fmt.Errorf("start_time is invalid")
	}
	if _, err := time.Parse("15:04:05", in.EndTime); err != nil {
		return Params{}, fmt.Errorf("end_time is invalid")
	}
	if len(in.DaysOfWeek) == 0 {
		return Params{}, fmt.Errorf("days_of_week is required")
	}

	switch in.Status {
	case "", "active":
		in.Status = "active"
	case "inactive":
	default:
		return Params{}, fmt.Errorf("status is invalid")
	}

	return in, nil
}

func FromStorage(value string) ([]Profile, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return []Profile{}, nil
	}

	var stored []storageProfile
	if err := json.Unmarshal([]byte(trimmed), &stored); err != nil {
		return nil, err
	}

	items := make([]Profile, 0, len(stored))
	for _, item := range stored {
		params, err := NewParams(Params{
			Name:          item.Name,
			Description:   item.Description,
			Enabled:       item.Enabled,
			Status:        item.Status,
			RetentionDays: item.RetentionDays,
			StartTime:     item.StartTime,
			EndTime:       item.EndTime,
			DaysOfWeek:    append([]uint32(nil), item.DaysOfWeek...),
		})
		if err != nil {
			return nil, err
		}

		profile := Profile{
			ID:            item.ID,
			Name:          params.Name,
			Description:   params.Description,
			Enabled:       params.Enabled,
			Status:        params.Status,
			RetentionDays: params.RetentionDays,
			StartTime:     params.StartTime,
			EndTime:       params.EndTime,
			DaysOfWeek:    params.DaysOfWeek,
			CreatedBy:     item.CreatedBy,
			UpdatedBy:     item.UpdatedBy,
		}
		if item.CreatedAt != "" {
			timestamp, err := time.Parse(time.RFC3339, item.CreatedAt)
			if err != nil {
				return nil, err
			}
			profile.CreatedAt = timestamp
		}
		if item.UpdatedAt != "" {
			timestamp, err := time.Parse(time.RFC3339, item.UpdatedAt)
			if err != nil {
				return nil, err
			}
			profile.UpdatedAt = timestamp
		}
		items = append(items, profile)
	}

	return items, nil
}

func ToStorage(items []Profile) (string, error) {
	stored := make([]storageProfile, 0, len(items))
	for _, item := range items {
		params, err := NewParams(Params{
			Name:          item.Name,
			Description:   item.Description,
			Enabled:       item.Enabled,
			Status:        item.Status,
			RetentionDays: item.RetentionDays,
			StartTime:     item.StartTime,
			EndTime:       item.EndTime,
			DaysOfWeek:    append([]uint32(nil), item.DaysOfWeek...),
		})
		if err != nil {
			return "", err
		}

		storedItem := storageProfile{
			ID:            item.ID,
			Name:          params.Name,
			Description:   params.Description,
			Enabled:       params.Enabled,
			Status:        params.Status,
			RetentionDays: params.RetentionDays,
			StartTime:     params.StartTime,
			EndTime:       params.EndTime,
			DaysOfWeek:    params.DaysOfWeek,
			CreatedBy:     item.CreatedBy,
			UpdatedBy:     item.UpdatedBy,
		}
		if !item.CreatedAt.IsZero() {
			storedItem.CreatedAt = item.CreatedAt.UTC().Format(time.RFC3339)
		}
		if !item.UpdatedAt.IsZero() {
			storedItem.UpdatedAt = item.UpdatedAt.UTC().Format(time.RFC3339)
		}
		stored = append(stored, storedItem)
	}

	payload, err := json.Marshal(stored)
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func NextID(items []Profile) uint64 {
	var maxID uint64
	for _, item := range items {
		if item.ID > maxID {
			maxID = item.ID
		}
	}
	return maxID + 1
}

func FindByID(items []Profile, profileID uint64) (Profile, int, bool) {
	for index, item := range items {
		if item.ID == profileID {
			return item, index, true
		}
	}
	return Profile{}, -1, false
}

func normalizeClock(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) == len("15:04") {
		return trimmed + ":00"
	}
	return trimmed
}

func normalizeDays(days []uint32) []uint32 {
	seen := make(map[uint32]struct{}, len(days))
	out := make([]uint32, 0, len(days))
	for _, day := range days {
		if day < 1 || day > 7 {
			continue
		}
		if _, ok := seen[day]; ok {
			continue
		}
		seen[day] = struct{}{}
		out = append(out, day)
	}
	slices.Sort(out)
	return out
}
