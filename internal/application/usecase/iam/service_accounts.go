package iam

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/service_account"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) ListServiceAccounts(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, st status.EntityStatus) ([]service_account.ServiceAccount, pagination.Meta, error) {
	if u.ServiceAccounts == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	scope, err := u.loadDelegatedAdminScope(ctx, rctx)
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	return u.ServiceAccounts.ListServiceAccounts(ctx, rctx, p, roleID, st, scope.restricted)
}

func (u Usecase) GetServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (service_account.ServiceAccount, error) {
	if u.ServiceAccounts == nil {
		return service_account.ServiceAccount{}, interfaces.ErrUnavailable
	}
	if serviceAccountID == 0 {
		return service_account.ServiceAccount{}, interfaces.ErrInvalidArgument
	}
	return u.ensureServiceAccountManageable(ctx, rctx, serviceAccountID)
}

func (u Usecase) CreateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, in service_account.ServiceAccount) (service_account.ServiceAccount, string, error) {
	if u.ServiceAccounts == nil {
		return service_account.ServiceAccount{}, "", interfaces.ErrUnavailable
	}
	clientID, err := generateServiceAccountClientID()
	if err != nil {
		return service_account.ServiceAccount{}, "", interfaces.ErrUnavailable
	}
	in.ClientID = clientID
	if err := in.Validate(); err != nil {
		return service_account.ServiceAccount{}, "", interfaces.ErrInvalidArgument
	}
	if err := u.EnsureRoleAssignable(ctx, rctx, in.RoleID); err != nil {
		return service_account.ServiceAccount{}, "", err
	}

	var (
		created service_account.ServiceAccount
		secret  string
	)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			in.ClientID, err = generateServiceAccountClientID()
			if err != nil {
				return service_account.ServiceAccount{}, "", interfaces.ErrUnavailable
			}
		}
		secret, err = generateServiceAccountSecret()
		if err != nil {
			return service_account.ServiceAccount{}, "", interfaces.ErrUnavailable
		}
		created, err = u.ServiceAccounts.CreateServiceAccount(ctx, rctx, in, secret)
		if err == nil {
			u.recordServiceAccountAudit(ctx, rctx, "iam.service_account.created", created, map[string]any{
				"service_account_id": created.ID,
				"client_id":          created.ClientID,
				"name":               created.Name,
				"role_id":            created.RoleID,
				"status":             created.Status,
			})
			return created, secret, nil
		}
		if !errors.Is(err, interfaces.ErrConflict) {
			return service_account.ServiceAccount{}, "", err
		}
	}
	return service_account.ServiceAccount{}, "", interfaces.ErrConflict
}

func (u Usecase) UpdateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, patch service_account.Patch) (service_account.ServiceAccount, error) {
	if u.ServiceAccounts == nil {
		return service_account.ServiceAccount{}, interfaces.ErrUnavailable
	}
	if serviceAccountID == 0 {
		return service_account.ServiceAccount{}, interfaces.ErrInvalidArgument
	}
	if _, err := u.ensureServiceAccountManageable(ctx, rctx, serviceAccountID); err != nil {
		return service_account.ServiceAccount{}, err
	}
	patch.Normalize()
	if err := patch.Validate(); err != nil {
		return service_account.ServiceAccount{}, interfaces.ErrInvalidArgument
	}
	if patch.RoleID != nil {
		if err := u.EnsureRoleAssignable(ctx, rctx, *patch.RoleID); err != nil {
			return service_account.ServiceAccount{}, err
		}
	}
	item, err := u.ServiceAccounts.UpdateServiceAccount(ctx, rctx, serviceAccountID, patch)
	if err != nil {
		return service_account.ServiceAccount{}, err
	}
	u.recordServiceAccountAudit(ctx, rctx, "iam.service_account.updated", item, map[string]any{
		"service_account_id": item.ID,
		"client_id":          item.ClientID,
		"name":               item.Name,
		"role_id":            item.RoleID,
		"status":             item.Status,
	})
	return item, nil
}

func (u Usecase) DeleteServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (bool, error) {
	if u.ServiceAccounts == nil {
		return false, interfaces.ErrUnavailable
	}
	if serviceAccountID == 0 {
		return false, interfaces.ErrInvalidArgument
	}
	before, beforeErr := u.ensureServiceAccountManageable(ctx, rctx, serviceAccountID)
	if beforeErr != nil {
		return false, beforeErr
	}
	deleted, err := u.ServiceAccounts.DeleteServiceAccount(ctx, rctx, serviceAccountID)
	if err != nil {
		return false, err
	}
	if deleted && beforeErr == nil {
		u.recordServiceAccountAudit(ctx, rctx, "iam.service_account.deleted", before, map[string]any{
			"service_account_id": before.ID,
			"client_id":          before.ClientID,
			"name":               before.Name,
			"role_id":            before.RoleID,
			"status":             before.Status,
		})
	}
	return deleted, nil
}

func (u Usecase) RotateServiceAccountSecret(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (service_account.ServiceAccount, string, error) {
	if u.ServiceAccounts == nil {
		return service_account.ServiceAccount{}, "", interfaces.ErrUnavailable
	}
	if serviceAccountID == 0 {
		return service_account.ServiceAccount{}, "", interfaces.ErrInvalidArgument
	}
	if _, err := u.ensureServiceAccountManageable(ctx, rctx, serviceAccountID); err != nil {
		return service_account.ServiceAccount{}, "", err
	}
	secret, err := generateServiceAccountSecret()
	if err != nil {
		return service_account.ServiceAccount{}, "", interfaces.ErrUnavailable
	}
	item, err := u.ServiceAccounts.RotateServiceAccountSecret(ctx, rctx, serviceAccountID, secret)
	if err != nil {
		return service_account.ServiceAccount{}, "", err
	}
	u.recordServiceAccountAudit(ctx, rctx, "iam.service_account.secret_rotated", item, map[string]any{
		"service_account_id": item.ID,
		"client_id":          item.ClientID,
		"name":               item.Name,
		"role_id":            item.RoleID,
		"status":             item.Status,
	})
	return item, secret, nil
}

func (u Usecase) recordServiceAccountAudit(ctx context.Context, rctx requestcontext.RequestContext, action string, item service_account.ServiceAccount, details map[string]any) {
	if u.ActivityLogs == nil {
		return
	}
	_, _ = u.ActivityLogs.Create(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       action,
		ResourceType: "service_account",
		ResourceID:   item.ID,
		DetailsJSON:  mustMarshalAuditDetails(details),
		IPAddress:    rctx.IP,
		UserAgent:    rctx.UserAgent,
	})
}

func generateServiceAccountClientID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return "vms_sa_" + hex.EncodeToString(raw[:]), nil
}

func generateServiceAccountSecret() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return strings.TrimRight(base64.RawURLEncoding.EncodeToString(raw[:]), "="), nil
}
