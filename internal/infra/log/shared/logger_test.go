package shared

import (
	"log/slog"
	"testing"
)

func TestNew_ReturnsLogger(t *testing.T) {
	t.Parallel()

	if logger := New("debug"); logger == nil {
		t.Fatalf("expected logger")
	}
}

func TestParseLevel(t *testing.T) {
	t.Parallel()

	cases := map[string]slog.Level{
		"debug":   slog.LevelDebug,
		"":        slog.LevelInfo,
		"info":    slog.LevelInfo,
		"warn":    slog.LevelWarn,
		"warning": slog.LevelWarn,
		"error":   slog.LevelError,
		"other":   slog.LevelInfo,
	}

	for input, want := range cases {
		if got := parseLevel(input); got != want {
			t.Fatalf("input=%q got=%v want=%v", input, got, want)
		}
	}
}
