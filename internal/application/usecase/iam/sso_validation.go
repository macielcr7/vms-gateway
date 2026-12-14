package iam

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	ssoservice "github.com/macielcr7/vms-gateway/internal/application/service/sso"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
)

var providerKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var domainLabelPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var scopePattern = regexp.MustCompile(`^[\x21\x23-\x5b\x5d-\x7e]+$`)

// SSOFieldError associates a configuration error with the corresponding form input.
type SSOFieldError struct {
	Field   string
	Message string
}

func (e *SSOFieldError) Error() string { return e.Field + ": " + e.Message }
func (e *SSOFieldError) Unwrap() error { return interfaces.ErrInvalidArgument }

func validateSSOConfig(in *identityproviderrepo.UpsertInput) error {
	if in.CreateOnly == in.UpdateOnly || in.Type != "oidc" {
		return interfaces.ErrInvalidArgument
	}
	if !providerKeyPattern.MatchString(in.ProviderKey) {
		return &SSOFieldError{"provider_key", "Use de 1 a 64 letras, números, hífens ou sublinhados."}
	}
	if in.ClientID == "" || utf8.RuneCountInString(in.ClientID) > 191 {
		return &SSOFieldError{"client_id", "Informe o identificador do cliente."}
	}
	if in.ClientSecret != nil && strings.TrimSpace(*in.ClientSecret) == "" {
		in.ClientSecret = nil
	}
	if in.CreateOnly && in.ClientSecret == nil {
		return &SSOFieldError{"client_secret", "Informe o segredo do cliente no cadastro."}
	}
	if !ssoservice.ValidIssuerURL(in.IssuerURL) || utf8.RuneCountInString(in.IssuerURL) > 255 {
		return &SSOFieldError{"issuer_url", "Use o endereço HTTPS do emissor, sem parâmetros ou fragmentos."}
	}
	callback, err := url.Parse(in.RedirectURL)
	if err != nil || !ssoservice.ValidCallbackURL(in.RedirectURL) || utf8.RuneCountInString(in.RedirectURL) > 255 || callback.EscapedPath() != "/v1/auth/sso/"+in.ProviderKey+"/callback" {
		return &SSOFieldError{"redirect_url", "A URL de retorno deve corresponder à chave do provedor."}
	}
	if len(in.Scopes) == 0 {
		in.Scopes = []string{"openid", "profile", "email"}
	}
	for i, scope := range in.Scopes {
		in.Scopes[i] = strings.TrimSpace(scope)
		if !scopePattern.MatchString(in.Scopes[i]) || strings.Contains(in.Scopes[i], ",") {
			return &SSOFieldError{"scopes", "Informe um escopo válido por item."}
		}
	}
	if !slices.Contains(in.Scopes, "openid") {
		return &SSOFieldError{"scopes", "Inclua o escopo openid."}
	}
	if in.AllowEmailLinking && len(in.AllowedEmailDomains) == 0 {
		return &SSOFieldError{"allowed_email_domains", "Indique os domínios autorizados para vincular por e-mail."}
	}
	for _, raw := range in.AllowedEmailDomains {
		domain := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "@")
		if !validEmailDomain(domain) {
			return &SSOFieldError{"allowed_email_domains", "Informe domínios válidos, sem curingas."}
		}
	}
	if utf8.RuneCountInString(in.DepartmentClaimKey) > 100 {
		return &SSOFieldError{"department_claim_key", "Use no máximo 100 caracteres."}
	}
	for idx, c := range in.RequiredClaims {
		key := strings.TrimSpace(c.ClaimKey)
		field := fmt.Sprintf("required_claims[%d]", idx)
		if key == "" || utf8.RuneCountInString(key) > 100 || strings.ContainsAny(key, "=\r\n") || len(c.AllowedValues) == 0 {
			return &SSOFieldError{field, "Cada regra precisa de um atributo e pelo menos um valor."}
		}
		for _, value := range c.AllowedValues {
			if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "|\r\n") {
				return &SSOFieldError{field, "Preencha todos os valores da regra."}
			}
		}
	}
	seen := make(map[string]uint64, len(in.RoleMappings))
	for idx, m := range in.RoleMappings {
		if strings.TrimSpace(m.ClaimValue) == "" || utf8.RuneCountInString(m.ClaimValue) > 191 || m.RoleID == 0 {
			return &SSOFieldError{fmt.Sprintf("role_mappings[%d]", idx), "Informe o valor do atributo e o papel correspondente."}
		}
		key := strings.ToLower(strings.TrimSpace(m.ClaimValue))
		if previous, exists := seen[key]; exists && previous != m.RoleID {
			return &SSOFieldError{fmt.Sprintf("role_mappings[%d]", idx), "Este valor já aponta para outro papel."}
		}
		seen[key] = m.RoleID
	}
	return nil
}

func validEmailDomain(value string) bool {
	if len(value) > 253 || !strings.Contains(value, ".") || net.ParseIP(value) != nil {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if !domainLabelPattern.MatchString(label) {
			return false
		}
	}
	return true
}
