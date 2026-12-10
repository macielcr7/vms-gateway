package condominium

import (
	condominiumentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/condominium"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPICondominium(item condominiumentity.Condominium) openapi.Condominium {
	out := openapi.Condominium{
		Id:     int64(item.ID),
		Name:   item.Name,
		Status: openapi.CondominiumStatus(item.Status),
	}
	out.Address = shared.StringPtrIfNonEmpty(item.Address)
	out.CreatedAt = shared.TimePtrIfNonZero(item.CreatedAt)
	out.UpdatedAt = shared.TimePtrIfNonZero(item.UpdatedAt)
	return out
}
