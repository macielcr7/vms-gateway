package grpcdb

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func tsPtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	value := ts.AsTime().UTC()
	return &value
}
