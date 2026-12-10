package shared

import (
	"time"
)

func StringPtrIfNonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func IntPtrIfNonZero(v uint32) *int {
	if v == 0 {
		return nil
	}
	i := int(v)
	return &i
}

func BoolPtrIfTrue(b bool) *bool {
	if !b {
		return nil
	}
	v := b
	return &v
}

func TimePtrIfNonZero(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}

func StringPtr[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}
