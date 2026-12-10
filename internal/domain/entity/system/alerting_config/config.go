package alertingconfig

import (
	"strings"
	"time"
)

type Config struct {
	SlackMaintenanceCalendarUTC string
	EmailMaintenanceCalendarUTC string
}

func (c Config) Normalize() Config {
	c.SlackMaintenanceCalendarUTC = strings.TrimSpace(c.SlackMaintenanceCalendarUTC)
	c.EmailMaintenanceCalendarUTC = strings.TrimSpace(c.EmailMaintenanceCalendarUTC)
	return c
}

func IsValidCalendarValue(value string) bool {
	if strings.TrimSpace(value) == "" {
		return true
	}
	return len(parseCalendarWindowsValue(value)) > 0
}

type calendarWindow struct {
	Start time.Time
	End   time.Time
}

func parseCalendarWindowsValue(value string) []calendarWindow {
	segments := strings.Split(value, ";")
	items := make([]calendarWindow, 0, len(segments))
	for _, segment := range segments {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		window, ok := parseCalendarWindow(segment)
		if !ok {
			return nil
		}
		items = append(items, window)
	}
	if len(items) == 0 {
		return nil
	}
	return items
}

func parseCalendarWindow(value string) (calendarWindow, bool) {
	parts := strings.SplitN(strings.TrimSpace(value), "..", 2)
	start, startIsDate, ok := parseCalendarMoment(parts[0])
	if !ok {
		return calendarWindow{}, false
	}
	if len(parts) == 1 {
		if !startIsDate {
			return calendarWindow{}, false
		}
		return calendarWindow{Start: start, End: start.Add(24 * time.Hour)}, true
	}

	end, endIsDate, ok := parseCalendarMoment(parts[1])
	if !ok {
		return calendarWindow{}, false
	}
	if endIsDate {
		end = end.Add(24 * time.Hour)
	}
	if !end.After(start) {
		return calendarWindow{}, false
	}
	return calendarWindow{Start: start, End: end}, true
}

func parseCalendarMoment(value string) (time.Time, bool, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, false, false
	}

	if parsed, err := time.ParseInLocation("2006-01-02", trimmed, time.UTC); err == nil {
		return parsed.UTC(), true, true
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05Z07:00"} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.UTC(), false, true
		}
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, trimmed, time.UTC); err == nil {
			return parsed.UTC(), false, true
		}
	}
	return time.Time{}, false, false
}
