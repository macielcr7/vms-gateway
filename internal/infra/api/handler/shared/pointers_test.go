package shared

import (
	"testing"
	"time"
)

func TestStringPtrIfNonEmpty(t *testing.T) {
	if StringPtrIfNonEmpty("") != nil {
		t.Fatalf("expected nil")
	}
	p := StringPtrIfNonEmpty("x")
	if p == nil || *p != "x" {
		t.Fatalf("unexpected value")
	}
}

func TestIntPtrIfNonZero(t *testing.T) {
	if IntPtrIfNonZero(0) != nil {
		t.Fatalf("expected nil")
	}
	p := IntPtrIfNonZero(2)
	if p == nil || *p != 2 {
		t.Fatalf("unexpected value")
	}
}

func TestBoolPtrIfTrue(t *testing.T) {
	if BoolPtrIfTrue(false) != nil {
		t.Fatalf("expected nil")
	}
	p := BoolPtrIfTrue(true)
	if p == nil || *p != true {
		t.Fatalf("unexpected value")
	}
}

func TestTimePtrIfNonZero_UTC(t *testing.T) {
	if TimePtrIfNonZero(time.Time{}) != nil {
		t.Fatalf("expected nil")
	}

	local := time.Date(2026, 2, 28, 10, 0, 0, 0, time.FixedZone("X", -3*60*60))
	p := TimePtrIfNonZero(local)
	if p == nil {
		t.Fatalf("expected time")
	}
	if p.Location() != time.UTC {
		t.Fatalf("expected UTC, got %v", p.Location())
	}
}

func TestStringPtr(t *testing.T) {
	if StringPtr[string](nil) != "" {
		t.Fatalf("expected empty")
	}

	type MyString string
	v := MyString("x")
	if got := StringPtr(&v); got != "x" {
		t.Fatalf("got=%q", got)
	}
}
