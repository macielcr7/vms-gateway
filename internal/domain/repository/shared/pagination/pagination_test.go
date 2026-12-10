package pagination

import "testing"

func TestPagination_ZeroValues(t *testing.T) {
	var p Pagination
	if p.Page != 0 || p.PerPage != 0 || p.Sort != "" || p.Order != "" || p.Query != "" {
		t.Fatalf("expected zero values")
	}

	var m Meta
	if m.Page != 0 || m.PerPage != 0 || m.Total != 0 {
		t.Fatalf("expected zero values")
	}
}
