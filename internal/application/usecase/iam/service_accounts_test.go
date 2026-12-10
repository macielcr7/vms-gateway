package iam

import (
	"context"
	"encoding/json"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	serviceaccountentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/service_account"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	serviceaccountrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/service_account"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type serviceAccountRepoSpy struct {
	getFn    func(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (serviceaccountentity.ServiceAccount, error)
	createFn func(ctx context.Context, rctx requestcontext.RequestContext, in serviceaccountentity.ServiceAccount, clientSecret string) (serviceaccountentity.ServiceAccount, error)
	updateFn func(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, patch serviceaccountentity.Patch) (serviceaccountentity.ServiceAccount, error)
	deleteFn func(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (bool, error)
	rotateFn func(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, clientSecret string) (serviceaccountentity.ServiceAccount, error)
}

func (s serviceAccountRepoSpy) ListServiceAccounts(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, status.EntityStatus, bool) ([]serviceaccountentity.ServiceAccount, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (s serviceAccountRepoSpy) GetServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (serviceaccountentity.ServiceAccount, error) {
	if s.getFn != nil {
		return s.getFn(ctx, rctx, serviceAccountID)
	}
	return serviceaccountentity.ServiceAccount{}, nil
}

func (s serviceAccountRepoSpy) CreateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, in serviceaccountentity.ServiceAccount, clientSecret string) (serviceaccountentity.ServiceAccount, error) {
	if s.createFn != nil {
		return s.createFn(ctx, rctx, in, clientSecret)
	}
	return serviceaccountentity.ServiceAccount{}, nil
}

func (s serviceAccountRepoSpy) UpdateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, patch serviceaccountentity.Patch) (serviceaccountentity.ServiceAccount, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, rctx, serviceAccountID, patch)
	}
	return serviceaccountentity.ServiceAccount{}, nil
}

func (s serviceAccountRepoSpy) DeleteServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (bool, error) {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, rctx, serviceAccountID)
	}
	return true, nil
}

func (s serviceAccountRepoSpy) RotateServiceAccountSecret(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, clientSecret string) (serviceaccountentity.ServiceAccount, error) {
	if s.rotateFn != nil {
		return s.rotateFn(ctx, rctx, serviceAccountID, clientSecret)
	}
	return serviceaccountentity.ServiceAccount{}, nil
}

var _ serviceaccountrepo.Repository = serviceAccountRepoSpy{}

func TestServiceAccounts_Update_AuditsAction(t *testing.T) {
	logs := &activityLogRepoSpy{}
	uc := Usecase{
		ServiceAccounts: serviceAccountRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, serviceAccountID uint64) (serviceaccountentity.ServiceAccount, error) {
				return serviceaccountentity.ServiceAccount{
					ID:       serviceAccountID,
					ClientID: "vms_sa_gateway",
					Name:     "Gateway API",
					RoleID:   7,
					Status:   status.EntityStatusActive,
				}, nil
			},
			updateFn: func(_ context.Context, _ requestcontext.RequestContext, serviceAccountID uint64, patch serviceaccountentity.Patch) (serviceaccountentity.ServiceAccount, error) {
				return serviceaccountentity.ServiceAccount{
					ID:       serviceAccountID,
					ClientID: "vms_sa_gateway",
					Name:     "Gateway API",
					RoleID:   7,
					Status:   status.EntityStatusActive,
				}, nil
			},
		},
		Roles:           roleRepoSpy{},
		RolePermissions: newFullAccessRolePermissionsSpy(),
		ActivityLogs:    logs,
	}

	name := "Gateway API"
	_, err := uc.UpdateServiceAccount(context.Background(), requestcontext.RequestContext{UserID: 11, RoleID: 99, IP: "1.1.1.1", UserAgent: "Chrome"}, 4, serviceaccountentity.Patch{Name: &name})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "iam.service_account.updated" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
	if logs.inputs[0].UserID != 11 {
		t.Fatalf("user_id=%d", logs.inputs[0].UserID)
	}
	if logs.inputs[0].ResourceType != "service_account" || logs.inputs[0].ResourceID != 4 {
		t.Fatalf("unexpected resource: %#v", logs.inputs[0])
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(logs.inputs[0].DetailsJSON), &details); err != nil {
		t.Fatalf("invalid details_json: %v", err)
	}
	if details["client_id"] != "vms_sa_gateway" {
		t.Fatalf("unexpected details: %#v", details)
	}
}

func TestServiceAccounts_Delete_AuditsAction(t *testing.T) {
	logs := &activityLogRepoSpy{}
	uc := Usecase{
		ServiceAccounts: serviceAccountRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, serviceAccountID uint64) (serviceaccountentity.ServiceAccount, error) {
				return serviceaccountentity.ServiceAccount{
					ID:       serviceAccountID,
					ClientID: "vms_sa_partner",
					Name:     "Partner Sync",
					RoleID:   9,
					Status:   status.EntityStatusInactive,
				}, nil
			},
			deleteFn: func(_ context.Context, _ requestcontext.RequestContext, serviceAccountID uint64) (bool, error) {
				return true, nil
			},
		},
		Roles:           roleRepoSpy{},
		RolePermissions: newFullAccessRolePermissionsSpy(),
		ActivityLogs:    logs,
	}

	deleted, err := uc.DeleteServiceAccount(context.Background(), requestcontext.RequestContext{UserID: 17, RoleID: 99}, 6)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !deleted {
		t.Fatalf("expected deleted")
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "iam.service_account.deleted" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}

func TestServiceAccounts_RotateSecret_AuditsAction(t *testing.T) {
	logs := &activityLogRepoSpy{}
	uc := Usecase{
		ServiceAccounts: serviceAccountRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, serviceAccountID uint64) (serviceaccountentity.ServiceAccount, error) {
				return serviceaccountentity.ServiceAccount{
					ID:       serviceAccountID,
					ClientID: "vms_sa_gateway",
					Name:     "Gateway API",
					RoleID:   7,
					Status:   status.EntityStatusActive,
				}, nil
			},
			rotateFn: func(_ context.Context, _ requestcontext.RequestContext, serviceAccountID uint64, clientSecret string) (serviceaccountentity.ServiceAccount, error) {
				if clientSecret == "" {
					t.Fatalf("expected generated secret")
				}
				return serviceaccountentity.ServiceAccount{
					ID:       serviceAccountID,
					ClientID: "vms_sa_gateway",
					Name:     "Gateway API",
					RoleID:   7,
					Status:   status.EntityStatusActive,
				}, nil
			},
		},
		Roles:           roleRepoSpy{},
		RolePermissions: newFullAccessRolePermissionsSpy(),
		ActivityLogs:    logs,
	}

	_, _, err := uc.RotateServiceAccountSecret(context.Background(), requestcontext.RequestContext{UserID: 21, RoleID: 99}, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "iam.service_account.secret_rotated" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}
