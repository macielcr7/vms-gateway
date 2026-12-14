package dashboardsummary

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

func TestFleetCSVFirstPageFailureIsJSON(t *testing.T) {
	w := httptest.NewRecorder()
	writeFleetInventoryCSV(w, "test.csv", func(io.Writer) error { return interfaces.ErrInvalidArgument })
	if w.Code != http.StatusBadRequest || w.Header().Get("Content-Disposition") != "" || w.Body.Len() == 0 {
		t.Fatalf("status=%d headers=%v", w.Code, w.Header())
	}
}

func TestFleetCSVAbortsAfterPartialResponse(t *testing.T) {
	w := httptest.NewRecorder()
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler || w.Body.String() != "id\n1\n" || w.Header().Get("Content-Disposition") == "" {
			t.Fatalf("recover=%v headers=%v body=%s", rec, w.Header(), w.Body)
		}
	}()
	writeFleetInventoryCSV(w, "test.csv", func(dst io.Writer) error {
		_, _ = io.WriteString(dst, "id\n1\n")
		return interfaces.ErrUnavailable
	})
}
