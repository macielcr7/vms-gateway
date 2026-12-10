package catalog

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func TestDvrs_ListDvrs_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, _, err := uc.ListDvrs(context.Background(), requestcontext.RequestContext{}, domainpagination.Pagination{}, dvr.DvrStatusUnspecified, "")
	if err != interfaces.ErrUnavailable {
		t.Fatalf("err=%v", err)
	}
}
