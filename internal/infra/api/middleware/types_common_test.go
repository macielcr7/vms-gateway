package middleware

import "testing"

func TestHTTPError_Basics(t *testing.T) {
	e := HTTPError{Status: 400, Code: "bad_request", Message: "x"}
	if e.Status != 400 || e.Code == "" || e.Message == "" {
		t.Fatalf("unexpected")
	}
}
