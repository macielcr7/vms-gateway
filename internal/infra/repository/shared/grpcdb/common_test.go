package grpcdb

import (
	"testing"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
)

func TestStatusConversions(t *testing.T) {
	if ToCommonDvrStatus(dvr.DvrStatusActive) != commonpb.DvrStatus_DVR_STATUS_ACTIVE {
		t.Fatalf("unexpected conversion")
	}
}
