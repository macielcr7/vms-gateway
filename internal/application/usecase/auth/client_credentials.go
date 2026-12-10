package auth

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
)

func (u Usecase) ClientCredentials(ctx context.Context, rctx requestcontext.RequestContext, clientID, clientSecret, ipAddress, userAgent string, now time.Time) (LoginResult, error) {
	if u.ServiceAccounts == nil || u.TokenSigner == nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}

	clientID = strings.TrimSpace(clientID)
	if clientID == "" || strings.TrimSpace(clientSecret) == "" {
		return LoginResult{}, interfaces.ErrInvalidArgument
	}

	authAccount, err := u.ServiceAccounts.AuthenticateServiceAccount(ctx, rctx, clientID, clientSecret)
	if err != nil {
		if err == interfaces.ErrUnauthorized {
			u.observeAuthEvent("client_credentials", "denied")
			u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
				Action:       "auth.client_credentials.denied",
				ResourceType: "service_account",
				DetailsJSON: marshalAuditDetails(map[string]any{
					"client_id": clientID,
				}),
				IPAddress: ipAddress,
				UserAgent: userAgent,
			})
		}
		return LoginResult{}, err
	}

	now = now.UTC()
	sessionID := session.ServiceAccountSessionID(authAccount.ServiceAccountID)
	accessToken, expiresAt, err := u.TokenSigner.SignAccessToken(sessionID, 0, authAccount.RoleID, u.AccessTTL, now)
	if err != nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}

	u.observeAuthEvent("client_credentials", "success")
	u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
		Action:       "auth.client_credentials.success",
		ResourceType: "service_account",
		ResourceID:   authAccount.ServiceAccountID,
		DetailsJSON: marshalAuditDetails(map[string]any{
			"client_id": authAccount.ClientID,
		}),
		IPAddress: ipAddress,
		UserAgent: userAgent,
		SessionID: strconv.FormatUint(sessionID, 10),
	})

	return LoginResult{
		AccessToken:  accessToken,
		TokenType:    "Bearer",
		ExpiresInSec: int(time.Until(expiresAt).Seconds()),
		SessionID:    sessionID,
	}, nil
}
