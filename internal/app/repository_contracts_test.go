package app_test

import (
	"testing"

	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	authuserrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/auth_user"
	sessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	camerarepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/camera"
	dvrrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/dvr"
	permissionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/permission"
	rolerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role"
	rolepermissionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role_permission"
	userrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/user"
	idempotencykeyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	configrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/config"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
	activityloggrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/auth/activity_log/grpcdb"
	authusergrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/auth/auth_user/grpcdb"
	sessiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/auth/session/grpcdb"
	cameragrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/catalog/camera/grpcdb"
	dvrgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/catalog/dvr/grpcdb"
	permissiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/permission/grpcdb"
	rolegrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/role/grpcdb"
	rolepermissiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/role_permission/grpcdb"
	usergrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/user/grpcdb"
	idempotencykeygrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/idempotency/key/grpcdb"
	alertgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/alert/grpcdb"
	configgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/config/grpcdb"
	recordinggrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/recording/grpcdb"
	replaysessiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/replay_session/grpcdb"
)

var (
	_ activitylogrepo.Repository     = (*activityloggrpcdb.Repository)(nil)
	_ authuserrepo.Repository        = (*authusergrpcdb.Repository)(nil)
	_ sessionrepo.Repository         = (*sessiongrpcdb.Repository)(nil)
	_ camerarepo.Repository          = (*cameragrpcdb.Repository)(nil)
	_ dvrrepo.Repository             = (*dvrgrpcdb.Repository)(nil)
	_ permissionrepo.Repository      = (*permissiongrpcdb.Repository)(nil)
	_ rolerepo.Repository            = (*rolegrpcdb.Repository)(nil)
	_ rolepermissionrepo.Repository  = (*rolepermissiongrpcdb.Repository)(nil)
	_ userrepo.Repository            = (*usergrpcdb.Repository)(nil)
	_ idempotencykeyrepo.Repository  = (*idempotencykeygrpcdb.Repository)(nil)
	_ alertrepo.Repository           = (*alertgrpcdb.Repository)(nil)
	_ configrepo.Repository          = (*configgrpcdb.Repository)(nil)
	_ recordingrepo.Repository       = (*recordinggrpcdb.Repository)(nil)
	_ replaysessionrepo.Repository   = (*replaysessiongrpcdb.Repository)(nil)
)

func TestRepositoryContractsCompile(t *testing.T) {}
