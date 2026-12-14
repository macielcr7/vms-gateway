package iam

import (
	"context"
	"errors"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
)

// ConnectionChecker performs OIDC discovery without issuing credentials or starting a session.
type ConnectionChecker interface {
	CheckConnection(context.Context, interfaces.SSOProviderConfig) error
}

// ConnectionTest describes the last discovery attempt for a saved configuration.
type ConnectionTest struct {
	TestedAt time.Time
	Success  bool
	Message  string
}

// TestSSOConnection probes the saved configuration, including an inactive draft.
func (u Usecase) TestSSOConnection(ctx context.Context, rctx requestcontext.RequestContext, providerKey string) (ConnectionTest, error) {
	var result ConnectionTest
	if u.SSOChecker == nil || u.SSOTests == nil {
		return result, interfaces.ErrUnavailable
	}
	if !providerKeyPattern.MatchString(providerKey) {
		return result, interfaces.ErrInvalidArgument
	}
	// An intervening edit must invalidate the attempt even while fetching the configuration.
	result.TestedAt = time.Now().UTC()
	item, err := u.GetIdentityProviderByProviderKey(ctx, rctx, providerKey)
	if err != nil {
		return result, err
	}
	if item.MetadataOnly {
		return result, interfaces.ErrConflict
	}
	if item.ClientSecret == "" || item.ClientID == "" || item.RedirectURL == "" || item.IssuerURL == "" {
		return result, interfaces.ErrInvalidArgument
	}
	testCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	err = u.SSOChecker.CheckConnection(testCtx, interfaces.SSOProviderConfig{
		ID: item.ProviderKey, Name: item.Name, Type: item.Type, IssuerURL: item.IssuerURL, ClientID: item.ClientID,
		ClientSecret: item.ClientSecret, RedirectURL: item.RedirectURL, Scopes: item.Scopes,
	})
	if ctx.Err() != nil {
		return ConnectionTest{}, ctx.Err()
	}
	// Never store raw provider errors, remote response bodies or credentials.
	switch {
	case err == nil:
		result.Success = true
		result.Message = "Configuração OIDC encontrada. Valide as credenciais com um login piloto."
	case errors.Is(err, context.DeadlineExceeded) || testCtx.Err() != nil:
		result.Message = "O provedor excedeu o tempo de resposta. Verifique a conectividade."
	default:
		result.Message = "Falha ao consultar a configuração OIDC. Confira o emissor, o certificado e os destinos permitidos."
	}
	if err := u.SSOTests.RecordConnectionTest(ctx, rctx, item.ProviderKey, result.TestedAt, result.Success, result.Message); err != nil {
		return ConnectionTest{}, err
	}
	u.recordIAMAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID: rctx.UserID, Action: "iam.identity_provider.tested", ResourceType: "identity_provider", ResourceID: item.ID,
		DetailsJSON: mustMarshalAuditDetails(map[string]any{"provider_key": item.ProviderKey, "success": result.Success}),
		IPAddress:   rctx.IP, UserAgent: rctx.UserAgent,
	})
	return result, nil
}
