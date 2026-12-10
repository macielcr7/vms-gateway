package timerange

import (
	"errors"
	"time"
)

type TimeRange struct {
	Start time.Time
	End   time.Time
}

func NewTimeRange(start, end time.Time) (TimeRange, error) {
	tr := TimeRange{Start: start, End: end}
	if err := tr.Validate(); err != nil {
		return TimeRange{}, err
	}
	return tr, nil
}

func (t TimeRange) Validate() error {
	if t.Start.IsZero() || t.End.IsZero() {
		return errors.New("start and end are required")
	}
	if !t.End.After(t.Start) {
		return errors.New("end must be after start")
	}
	return nil
}
