package session

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
)

type Repository interface {
	CreateSession(ctx context.Context, rctx requestcontext.RequestContext, userID, authGeneration uint64, refreshTokenHash string, expiresAt time.Time, ipAddress, userAgent string) (uint64, error)
	GetSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error)
	GetSessionByRefreshTokenHash(ctx context.Context, rctx requestcontext.RequestContext, refreshTokenHash string) (sessionentity.Session, error)
	LogoutSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (bool, error)
	LogoutUserSessions(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (uint64, error)
}

// RefreshRepository supports conditional rotation in addition to session management.
type RefreshRepository interface {
	Repository
	RotateSessionRefreshTokenIfCurrent(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, expectedHash, refreshTokenHash string, expiresAt time.Time) (bool, error)
}
