package vmsops

import "fmt"

func defaultLiveStreamID(dvrID, cameraID uint64) string {
	return fmt.Sprintf("camera-%d-%d", dvrID, cameraID)
}
