package vmsops

import "testing"

func TestUsecase_ZeroValue(t *testing.T) {
	var u Usecase
	if u.Engine != nil {
		t.Fatalf("expected nil")
	}
}
