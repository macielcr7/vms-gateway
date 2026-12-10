package dvr_engine_lease

import "testing"

func TestLease_CarriesOwnershipData(t *testing.T) {
	lease := Lease{
		DvrID:               10,
		OwnerEngineID:       "engine-a",
		OwnerAddr:           "engine-a:50052",
		FencingToken:        9,
		RemainingTTLSeconds: 60,
		Expired:             false,
	}

	if lease.DvrID != 10 || lease.OwnerEngineID != "engine-a" || lease.OwnerAddr != "engine-a:50052" {
		t.Fatalf("lease=%+v", lease)
	}
	if lease.FencingToken != 9 || lease.RemainingTTLSeconds != 60 || lease.Expired {
		t.Fatalf("lease=%+v", lease)
	}
}

func TestOwnerCount_CarriesActiveLeaseCount(t *testing.T) {
	count := OwnerCount{OwnerEngineID: "engine-a", ActiveDvrCount: 3}
	if count.OwnerEngineID != "engine-a" || count.ActiveDvrCount != 3 {
		t.Fatalf("count=%+v", count)
	}
}
