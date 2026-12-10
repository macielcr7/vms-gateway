package openapi

import "testing"

func TestGetSwagger_Loads(t *testing.T) {
	sw, err := GetSwagger()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sw == nil {
		t.Fatalf("expected swagger")
	}
	if sw.Info == nil || sw.Info.Title == "" {
		t.Fatalf("expected info title")
	}
	if sw.Paths == nil || len(sw.Paths.Map()) == 0 {
		t.Fatalf("expected paths")
	}
}
