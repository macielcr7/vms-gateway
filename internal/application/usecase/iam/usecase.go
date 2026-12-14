package iam

import (
	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	permissionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/permission"
	rolerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role"
	rolepermissionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role_permission"
	serviceaccountrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/service_account"
	userrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/user"
)

type Usecase struct {
	SSOBootstrapConfig *interfaces.SSOProviderConfig
	SSOChecker         ConnectionChecker
	SSOTests           identityproviderrepo.ConnectionTestRecorder
	Users              userrepo.Repository
	ServiceAccounts    serviceaccountrepo.Repository
	IdentityProviders  identityproviderrepo.Repository
	ExternalIdentities externalidentityrepo.Repository
	Roles              rolerepo.Repository
	Permissions        permissionrepo.Repository
	RolePermissions    rolepermissionrepo.Repository
	ActivityLogs       activitylogrepo.Repository
	RBACCache          interfaces.RBACInvalidator
}
