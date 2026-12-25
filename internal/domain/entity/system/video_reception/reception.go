package videoreception

import "time"

type Sample struct {
	SessionID, CameraID        uint64
	Profile                    string
	Received, Lost, DurationMS uint32
	ObservedAt                 time.Time
}

type Hour struct {
	HourStart, LastObservedAt            time.Time
	Profile                              string
	Windows, Received, Lost, LossWindows uint64
}

type History struct {
	Items     []Hour
	AlertOpen bool
}
