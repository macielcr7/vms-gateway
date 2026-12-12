package grpcdb

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRepository_RotateSessionRefreshTokenIfCurrent(t *testing.T) {
	for _, tt := range []struct {
		name    string
		updated bool
		rpcCode codes.Code
		wantErr error
	}{
		{name: "updated", updated: true},
		{name: "stale hash"},
		{name: "older Database", rpcCode: codes.Unimplemented, wantErr: interfaces.ErrUnavailable},
		{name: "Database timeout", rpcCode: codes.DeadlineExceeded, wantErr: interfaces.ErrUnavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &rotateAuthClient{result: tt.updated, err: status.Error(tt.rpcCode, tt.name)}
			repo := New(&grpcdbshared.Client{Auth: fake})
			expiresAt := time.Date(2026, time.December, 10, 2, 0, 0, 0, time.UTC)
			updated, err := repo.RotateSessionRefreshTokenIfCurrent(context.Background(), requestcontext.RequestContext{}, 51, "old-hash", "new-hash", expiresAt)
			if updated != tt.updated || !errors.Is(err, tt.wantErr) {
				t.Fatalf("updated=%v err=%v, want updated=%v err=%v", updated, err, tt.updated, tt.wantErr)
			}
			req := fake.request
			if req.GetSessionId() != 51 || req.GetExpectedRefreshTokenHash() != "old-hash" || req.GetRefreshTokenHash() != "new-hash" || !req.GetExpiresAt().AsTime().Equal(expiresAt) {
				t.Fatal("conditional RPC request did not carry both hashes and the session expiry")
			}
		})
	}
}

type rotateAuthClient struct {
	authpb.VmsDatabaseAuthServiceClient
	request *authpb.RotateSessionRefreshTokenIfCurrentRequest
	result  bool
	err     error
}

func (c *rotateAuthClient) RotateSessionRefreshTokenIfCurrent(_ context.Context, req *authpb.RotateSessionRefreshTokenIfCurrentRequest, _ ...grpc.CallOption) (*authpb.RotateSessionRefreshTokenIfCurrentResponse, error) {
	c.request = req
	return &authpb.RotateSessionRefreshTokenIfCurrentResponse{Updated: c.result}, c.err
}
