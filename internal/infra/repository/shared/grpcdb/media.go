package grpcdb

import "math"

// MeasuredMP4Duration maps the legacy proto scalar (zero when absent) to
// an optional measurement. Invalid values must not break JSON encoding.
func MeasuredMP4Duration(seconds float32) *float32 {
	if seconds > 0 && seconds <= math.MaxFloat32 {
		return &seconds
	}
	return nil
}
