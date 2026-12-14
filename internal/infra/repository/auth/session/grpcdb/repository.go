package grpcdb

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) CreateSession(ctx context.Context, rctx requestcontext.RequestContext, userID, authGeneration uint64, refreshTokenHash string, expiresAt time.Time, ipAddress, userAgent string) (uint64, error) {
	if authGeneration == 0 {
		return 0, interfaces.ErrUnavailable
	}
	resp, err := r.client.Auth.CreateSessionForGeneration(ctx, &authpb.CreateSessionForGenerationRequest{
		AuthGeneration: authGeneration,
		Session: &authpb.CreateSessionRequest{
			Context:          grpcdbshared.ToCommonRequestContext(rctx),
			UserId:           userID,
			RefreshTokenHash: refreshTokenHash,
			ExpiresAt:        timestamppb.New(expiresAt.UTC()),
			IpAddress:        ipAddress,
			UserAgent:        userAgent,
		},
	})
	if status.Code(err) == codes.Unimplemented {
		return 0, interfaces.ErrUnavailable
	}
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetSessionId(), nil
}

func (r *Repository) GetSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (session.Session, error) {
	resp, err := r.client.Auth.GetSessionById(ctx, &authpb.GetSessionByIdRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		SessionId: sessionID,
	})
	if err != nil {
		return session.Session{}, grpcdbshared.MapGRPCError(err)
	}
	// Older databases omit the flag. Never interpret an unknown policy as unrestricted.
	if resp.GetUserId() != 0 && resp.ForcePasswordChange == nil {
		return session.Session{}, interfaces.ErrUnavailable
	}
	exp := time.Time{}
	if resp.GetExpiresAt() != nil {
		exp = resp.ExpiresAt.AsTime().UTC()
	}
	return session.Session{
		ForcePasswordChange: resp.GetForcePasswordChange(),
		SessionID:           resp.GetSessionId(),
		UserID:              resp.GetUserId(),
		RoleID:              resp.GetRoleId(),
		CondominiumID:       resp.GetCondominiumId(),
		IsActive:            resp.GetIsActive(),
		ExpiresAt:           exp,
	}, nil
}

func (r *Repository) GetSessionByRefreshTokenHash(ctx context.Context, rctx requestcontext.RequestContext, refreshTokenHash string) (session.Session, error) {
	resp, err := r.client.Auth.GetSessionByRefreshTokenHash(ctx, &authpb.GetSessionByRefreshTokenHashRequest{
		Context:          grpcdbshared.ToCommonRequestContext(rctx),
		RefreshTokenHash: refreshTokenHash,
	})
	if err != nil {
		return session.Session{}, grpcdbshared.MapGRPCError(err)
	}
	if resp == nil || resp.ForcePasswordChange == nil {
		return session.Session{}, interfaces.ErrUnavailable
	}
	exp := time.Time{}
	if resp.GetExpiresAt() != nil {
		exp = resp.ExpiresAt.AsTime().UTC()
	}
	return session.Session{
		ForcePasswordChange: resp.GetForcePasswordChange(),
		SessionID:           resp.GetSessionId(),
		UserID:              resp.GetUserId(),
		RoleID:              resp.GetRoleId(),
		CondominiumID:       resp.GetCondominiumId(),
		IsActive:            resp.GetIsActive(),
		ExpiresAt:           exp,
	}, nil
}

func (r *Repository) RotateSessionRefreshTokenIfCurrent(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, expectedHash, refreshTokenHash string, expiresAt time.Time) (bool, error) {
	resp, err := r.client.Auth.RotateSessionRefreshTokenIfCurrent(ctx, &authpb.RotateSessionRefreshTokenIfCurrentRequest{
		Context:                  grpcdbshared.ToCommonRequestContext(rctx),
		SessionId:                sessionID,
		ExpectedRefreshTokenHash: expectedHash,
		RefreshTokenHash:         refreshTokenHash,
		ExpiresAt:                timestamppb.New(expiresAt.UTC()),
	})
	if status.Code(err) == codes.Unimplemented {
		return false, interfaces.ErrUnavailable
	}
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetUpdated(), nil
}

func (r *Repository) LogoutSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (bool, error) {
	resp, err := r.client.Auth.LogoutSession(ctx, &authpb.LogoutSessionRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		SessionId: sessionID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetLoggedOut(), nil
}

func (r *Repository) LogoutUserSessions(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (uint64, error) {
	resp, err := r.client.Auth.LogoutUserSessions(ctx, &authpb.LogoutUserSessionsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		UserId:  userID,
	})
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetAffected(), nil
}
