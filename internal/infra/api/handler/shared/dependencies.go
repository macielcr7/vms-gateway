package shared

import (
	"context"

	appinterfaces "github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoreception"
	authuc "github.com/macielcr7/vms-gateway/internal/application/usecase/auth"
	cataloguc "github.com/macielcr7/vms-gateway/internal/application/usecase/catalog"
	iamuc "github.com/macielcr7/vms-gateway/internal/application/usecase/iam"
	systemuc "github.com/macielcr7/vms-gateway/internal/application/usecase/system"
	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	authsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	idempotencykeyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

type Dependencies struct {
	VideoPerformance func() videoperformance.Snapshot
	VideoPlayback    func() videoperformance.Playback
	VideoReception   videoreception.Service
	AuthUC           authuc.Usecase
	CatalogUC        cataloguc.Usecase
	IamUC            iamuc.Usecase
	SystemUC         systemuc.Usecase
	VmsUC            vmsopsuc.Usecase

	TokenVerifier                 appinterfaces.AccessTokenVerifier
	SSOProvider                   appinterfaces.SSOProvider
	SSOProviderFactory            appinterfaces.SSOProviderFactory
	SSOBootstrapConfig            *appinterfaces.SSOProviderConfig
	AuthSessions                  authsessionrepo.Repository
	Idempotency                   idempotencykeyrepo.Repository
	EngineDir                     routingservice.EngineDirectory
	MediaConversionConfigNotifier appinterfaces.MediaConversionConfigNotifier
	MediaPlaybackStore            appinterfaces.MediaPlaybackStore
	MediaEvidenceStore            appinterfaces.MediaEvidenceStore
	MediaGenerator                *vmsshared.MediaGenerator
	MediaTransfers                *middleware.MediaTransfers
	DatabaseReady                 func(context.Context) error
	RabbitMQAvailable             func() bool

	RBAC      middleware.RBACChecker
	Collector middleware.MetricsCollector

	PublicLimiter        middleware.Limiter
	AuthLimiter          middleware.Limiter
	PublicMediaLimiter   middleware.Limiter
	AuthAdmissionLimiter middleware.Limiter
}
