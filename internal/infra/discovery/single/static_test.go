package single

import (
	"context"
	"testing"
)

func TestStaticDirectoryListReady(t *testing.T) {
	t.Parallel()

	dir := New("engine-0:50052")
	items, err := dir.ListReady(context.Background())
	if err != nil {
		t.Fatalf("ListReady error: %v", err)
	}
	if len(items) != 1 || items[0].Addr != "engine-0:50052" || items[0].EngineID != "single-engine" {
		t.Fatalf("items=%+v", items)
	}
}
