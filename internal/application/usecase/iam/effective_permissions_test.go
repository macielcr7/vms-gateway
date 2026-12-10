package iam

import (
	"slices"
	"testing"
)

func TestBuildEffectivePermissions_ReturnsSortedDirectPermissions(t *testing.T) {
	got := buildEffectivePermissions(map[string]struct{}{
		"live.manage":    {},
		"alerts.write":   {},
		"dashboard.read": {},
	})

	want := []string{
		"alerts.write",
		"dashboard.read",
		"live.manage",
	}

	if !slices.Equal(got, want) {
		t.Fatalf("permissions mismatch\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestBuildEffectivePermissions_DoesNotDeriveLegacyPermissions(t *testing.T) {
	got := buildEffectivePermissions(map[string]struct{}{
		"metrics.read": {},
		"users.write":  {},
	})

	want := []string{
		"metrics.read",
		"users.write",
	}

	if !slices.Equal(got, want) {
		t.Fatalf("legacy permissions should remain direct only\nwant: %#v\ngot:  %#v", want, got)
	}
}
