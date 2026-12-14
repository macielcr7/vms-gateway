package grpcdb

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	serviceaccount "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/service_account"
	idempotency "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
)

type legacyIAM struct {
	iampb.VmsDatabaseIamServiceClient
	calls []*iampb.IssueServiceAccountSecretRequest
}

func (f *legacyIAM) IssueServiceAccountSecret(_ context.Context, req *iampb.IssueServiceAccountSecretRequest, _ ...grpc.CallOption) (*iampb.IssueServiceAccountSecretResponse, error) {
	f.calls = append(f.calls, req)
	return nil, status.Error(codes.Unimplemented, "method unavailable")
}

func TestReservedSecretIssuanceHasNoFallbackOnOlderDatabase(t *testing.T) {
	client := &legacyIAM{}
	repo := New(&grpcdbshared.Client{IAM: client})
	ref := idempotency.Execution{Scope: "scope", Key: "key", OwnerToken: "owner"}
	ctx := idempotency.WithExecution(t.Context(), ref)
	if _, err := repo.CreateServiceAccount(ctx, requestcontext.RequestContext{}, serviceaccount.ServiceAccount{ClientID: "fixture"}, "fixture-secret"); !errors.Is(err, interfaces.ErrUnavailable) {
		t.Fatalf("create error = %v", err)
	}
	if _, err := repo.RotateServiceAccountSecret(ctx, requestcontext.RequestContext{}, 27, "fixture-secret"); !errors.Is(err, interfaces.ErrUnavailable) {
		t.Fatalf("rotate error = %v", err)
	}
	if len(client.calls) != 2 || client.calls[0].GetCreate().GetClientId() != "fixture" || client.calls[1].GetRotate().GetServiceAccountId() != 27 {
		t.Fatal("expected a single dedicated RPC for each mutation")
	}
	for _, req := range client.calls {
		if req.GetScope() != ref.Scope || req.GetIdempotencyKey() != ref.Key || req.GetOwnerToken() != ref.OwnerToken {
			t.Fatal("execution reference was not forwarded")
		}
	}
}
