package interfaces

import (
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
)

type AccessTokenSigner interface {
	SignAccessToken(sessionID, userID, roleID uint64, ttl time.Duration, now time.Time) (token string, expiresAt time.Time, err error)
}

type AccessTokenVerifier interface {
	VerifyAccessToken(token string, now time.Time) (session.Session, error)
}
