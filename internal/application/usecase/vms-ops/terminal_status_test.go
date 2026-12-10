package vmsops

import "testing"

func TestNormalizeTerminalStatus(t *testing.T) {
	t.Parallel()

	if got := normalizeTerminalStatus(" Failed "); got != "failed" {
		t.Fatalf("normalizeTerminalStatus()=%q", got)
	}
}

func TestIsTerminalStatus(t *testing.T) {
	t.Parallel()

	if !isTerminalStatus(terminalStatusCompleted) || !isTerminalStatus(terminalStatusFailed) {
		t.Fatalf("expected completed/failed terminal")
	}
	if isTerminalStatus("processing") {
		t.Fatalf("processing should not be terminal")
	}
}
