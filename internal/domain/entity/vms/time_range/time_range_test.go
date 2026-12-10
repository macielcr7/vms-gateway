package timerange

import (
	"testing"
	"time"
)

func TestTimeRange_Validate(t *testing.T) {
	_, err := NewTimeRange(time.Unix(10, 0), time.Unix(9, 0))
	if err == nil {
		t.Fatalf("expected error")
	}
}
