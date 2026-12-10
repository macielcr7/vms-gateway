package dvr

import (
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIDvr(d dvr.Dvr) openapi.Dvr {
	out := openapi.Dvr{
		Id:           int64(d.ID),
		Name:         d.Name,
		IpAddress:    d.IPAddress,
		Username:     d.Username,
		Manufacturer: openapi.DvrManufacturer(dvr.NormalizeManufacturer(d.Manufacturer)),
		Status:       openapi.DvrStatus(d.Status),
	}
	if d.CondominiumID != 0 {
		value := int64(d.CondominiumID)
		out.CondominiumId = &value
	}
	out.Description = shared.StringPtrIfNonEmpty(d.Description)
	out.Model = shared.StringPtrIfNonEmpty(d.Model)
	out.FirmwareVersion = shared.StringPtrIfNonEmpty(d.FirmwareVersion)
	out.SerialNumber = shared.StringPtrIfNonEmpty(d.SerialNumber)
	out.Port = shared.IntPtrIfNonZero(d.Port)
	out.MaxChannels = shared.IntPtrIfNonZero(d.MaxChannels)
	out.CreatedAt = shared.TimePtrIfNonZero(d.CreatedAt)
	out.UpdatedAt = shared.TimePtrIfNonZero(d.UpdatedAt)
	return out
}
