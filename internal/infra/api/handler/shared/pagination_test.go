package shared

import "testing"

func TestPaginationFromParams_Defaults(t *testing.T) {
	p, httpErr := PaginationFromParams(nil, nil, nil, nil, nil)
	if httpErr != nil {
		t.Fatalf("unexpected error: %v", httpErr)
	}
	if p.Page != 1 || p.PerPage != 50 {
		t.Fatalf("unexpected pagination: %+v", p)
	}
}

func TestPaginationFromParams_InvalidPage(t *testing.T) {
	page := 0
	_, httpErr := PaginationFromParams(&page, nil, nil, nil, nil)
	if httpErr == nil {
		t.Fatalf("expected error")
	}
}

func TestPaginationFromParams_InvalidOrder(t *testing.T) {
	order := "wat"
	_, httpErr := PaginationFromParams(nil, nil, nil, &order, nil)
	if httpErr == nil {
		t.Fatalf("expected error")
	}
}

func TestPaginationFromParams_TrimsValues(t *testing.T) {
	page := 2
	perPage := 10
	sort := "  name  "
	order := "  asc  "
	q := "  abc  "

	p, httpErr := PaginationFromParams(&page, &perPage, &sort, &order, &q)
	if httpErr != nil {
		t.Fatalf("unexpected error: %v", httpErr)
	}
	if p.Page != 2 || p.PerPage != 10 {
		t.Fatalf("unexpected pagination: %+v", p)
	}
	if p.Sort != "name" || p.Order != "asc" || p.Query != "abc" {
		t.Fatalf("unexpected values: %+v", p)
	}
}
