package vmsops

import (
	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
)

func toEngineDvrRuntime(d dvrentity.Dvr) interfaces.DvrRuntime {
	return interfaces.DvrRuntime{
		ID:           d.ID,
		IPAddress:    d.IPAddress,
		Port:         d.Port,
		Username:     d.Username,
		Password:     d.Password,
		Manufacturer: d.Manufacturer,
		Model:        d.Model,
	}
}
