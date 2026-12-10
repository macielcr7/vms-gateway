package grpcdb

import (
	"context"
	"strings"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	loginlockoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/login_lockout"
	loginlockoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/login_lockout"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) GetState(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string, now time.Time) (loginlockoutentity.State, error) {
	resp, err := r.client.Auth.GetLoginLockoutState(ctx, &authpb.GetLoginLockoutStateRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		UsernameOrEmail: strings.TrimSpace(usernameOrEmail),
		IpAddress:       strings.TrimSpace(ipAddress),
		Now:             timestamppb.New(now.UTC()),
	})
	if err != nil {
		return loginlockoutentity.State{}, grpcdbshared.MapGRPCError(err)
	}
	return mapState(resp.GetState()), nil
}

func (r *Repository) RegisterFailure(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string, now time.Time, policy loginlockoutrepo.Policy) (loginlockoutentity.State, bool, error) {
	resp, err := r.client.Auth.RegisterLoginFailure(ctx, &authpb.RegisterLoginFailureRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		UsernameOrEmail: strings.TrimSpace(usernameOrEmail),
		IpAddress:       strings.TrimSpace(ipAddress),
		Now:             timestamppb.New(now.UTC()),
		Policy: &authpb.LoginLockoutPolicy{
			Threshold:          policy.Threshold,
			WindowSeconds:      policy.WindowSeconds,
			BaseLockoutSeconds: policy.BaseLockoutSeconds,
			MaxLockoutSeconds:  policy.MaxLockoutSeconds,
		},
	})
	if err != nil {
		return loginlockoutentity.State{}, false, grpcdbshared.MapGRPCError(err)
	}
	return mapState(resp.GetState()), resp.GetLockoutTriggered(), nil
}

func (r *Repository) ClearState(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string) error {
	_, err := r.client.Auth.ClearLoginLockoutState(ctx, &authpb.ClearLoginLockoutStateRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		UsernameOrEmail: strings.TrimSpace(usernameOrEmail),
		IpAddress:       strings.TrimSpace(ipAddress),
	})
	return grpcdbshared.MapGRPCError(err)
}

func mapState(state *authpb.LoginLockoutState) loginlockoutentity.State {
	out := loginlockoutentity.State{}
	if state == nil {
		return out
	}
	out.Active = state.GetActive()
	out.FailuresInWindow = state.GetFailuresInWindow()
	out.LockoutLevel = state.GetLockoutLevel()
	if state.GetLockedUntil() != nil {
		out.LockedUntil = state.GetLockedUntil().AsTime().UTC()
	}
	if retryAfterSeconds := state.GetRetryAfterSeconds(); retryAfterSeconds > 0 {
		out.RetryAfter = time.Duration(retryAfterSeconds) * time.Second
	}
	return out
}

var _ loginlockoutrepo.Repository = (*Repository)(nil)
