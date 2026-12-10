package vmsops

import "strings"

const (
	terminalStatusCompleted = "completed"
	terminalStatusFailed    = "failed"
)

func normalizeTerminalStatus(status string) string {
	return strings.ToLower(strings.TrimSpace(status))
}

func isTerminalStatus(status string) bool {
	switch status {
	case terminalStatusCompleted, terminalStatusFailed:
		return true
	default:
		return false
	}
}
