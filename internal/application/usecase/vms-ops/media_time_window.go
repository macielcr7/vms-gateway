package vmsops

import "time"

func validMediaWindow(cameraID uint64, from, to *time.Time) bool {
	if from == nil && to == nil {
		return true
	}
	return cameraID != 0 && from != nil && to != nil && !from.IsZero() && !to.IsZero() &&
		from.Before(*to) && to.Sub(*from) <= 24*time.Hour
}
