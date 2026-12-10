package dvr_engine_lease

type Lease struct {
	DvrID               uint64
	OwnerEngineID       string
	OwnerAddr           string
	FencingToken        uint64
	RemainingTTLSeconds uint32
	Expired             bool
}

type OwnerCount struct {
	OwnerEngineID  string
	ActiveDvrCount uint64
}
