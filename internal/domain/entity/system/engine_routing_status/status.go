package engine_routing_status

import "time"

type Engine struct {
	EngineID        string
	PodName         string
	Addr            string
	Zone            string
	Draining        bool
	ActiveDvrLeases int
	SafeToStop      bool
}

type Evacuation struct {
	EngineID              string
	PodName               string
	StartedAt             *time.Time
	RequestedBy           string
	ReadyForStop          bool
	ReadyForStopAt        *time.Time
	ReadyForStopBy        string
	TargetReady           bool
	TargetSafeToStop      bool
	TargetActiveDvrLeases int
	OwnershipStabilized   bool
	AbortAllowed          bool
	BlockingReasons       []string
	StopAllowed           bool
	FinishAllowed         bool
	NextAction            string
}

type CompletedEvacuation struct {
	EngineID    string
	PodName     string
	CompletedAt *time.Time
	CompletedBy string
}

type Snapshot struct {
	DrainingEngineIDs        []string
	DrainingPodNames         []string
	ReadyEngines             int
	TotalActiveDvrLeases     int
	OrphanActiveDvrLeases    int
	DrainInProgress          bool
	EvacuatedEngineIDs       []string
	RecommendedDrainEngineID string
	RecommendedDrainPodName  string
	Engines                  []Engine
	ActiveEvacuation         *Evacuation
	LastCompletedEvacuation  *CompletedEvacuation
}
