package catalog

import (
	camerarepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/camera"
	condominiumrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/condominium"
	dvrrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/dvr"
)

type Usecase struct {
	Condominiums condominiumrepo.Repository
	Dvrs         dvrrepo.Repository
	Cameras      camerarepo.Repository
}
