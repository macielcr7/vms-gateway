package grpcdb

import (
	pb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
	"testing"
)

func TestIncidentProjectionGuardsAndCompleteness(t *testing.T) {
	at := timestamppb.Now()
	i := &pb.StorageIncident{Id: 5, DvrId: 11, CondominiumId: 3, OpenedAt: at, Revision: 2}
	for n := uint64(0); n <= 16; n++ {
		i.Members = append(i.Members, &pb.StorageIncidentMember{AlertId: n + 1, CameraId: n, Channel: uint32(n), StartedAt: at})
	}
	i.Events = []*pb.StorageIncidentEvent{{Id: 1, CreatedAt: at, Action: "opened", Notification: true}}
	row, err := mapIncident(i, 3, 5)
	if err != nil || len(row.Members) != 17 || row.Members[16].Channel != 16 || !row.Events[0].Notification || row.RecoveredAt != nil {
		t.Fatal("lost member or event", err)
	}
	if _, err := mapIncident(i, 4, 5); err == nil {
		t.Fatal("cross-tenant incident")
	}
	if _, err := mapIncident(i, 3, 6); err == nil {
		t.Fatal("wrong incident")
	}
	i.Members[1] = nil
	if _, err := mapIncident(i, 3, 5); err == nil {
		t.Fatal("partial member list accepted")
	}
}
