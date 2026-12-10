package alertingconfig

import "testing"

func TestConfig_Normalize(t *testing.T) {
	cfg := Config{
		SlackMaintenanceCalendarUTC: " 2026-12-25 ",
		EmailMaintenanceCalendarUTC: " 2026-12-31..2027-01-01 ",
	}.Normalize()

	if cfg.SlackMaintenanceCalendarUTC != "2026-12-25" {
		t.Fatalf("slack=%q", cfg.SlackMaintenanceCalendarUTC)
	}
	if cfg.EmailMaintenanceCalendarUTC != "2026-12-31..2027-01-01" {
		t.Fatalf("email=%q", cfg.EmailMaintenanceCalendarUTC)
	}
}

func TestIsValidCalendarValue(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{"", true},
		{"2026-12-25", true},
		{"2026-12-25..2026-12-27", true},
		{"2026-12-25T10:00..2026-12-25T12:00", true},
		{"2026-12-25T10:00Z..2026-12-25T12:00Z", true},
		{"2026-12-25;", true},
		{"2026-12-25T10:00", false},
		{"2026-12-25..2026-12-24", false},
		{"wat", false},
	}

	for _, tc := range cases {
		if got := IsValidCalendarValue(tc.value); got != tc.want {
			t.Fatalf("value=%q got=%v want=%v", tc.value, got, tc.want)
		}
	}
}
