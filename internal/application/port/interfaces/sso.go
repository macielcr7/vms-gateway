package interfaces

import "context"

type SSOProviderDescriptor struct {
	ID        string
	Name      string
	Type      string
	IssuerURL string
	StartURL  string
}

type SSOIdentity struct {
	ProviderID    string
	Subject       string
	Email         string
	FullName      string
	EmailVerified bool
	Claims        map[string][]string
}

type SSOProviderConfig struct {
	ID                  string
	Name                string
	Type                string
	IssuerURL           string
	ClientID            string
	ClientSecret        string
	RedirectURL         string
	Scopes              []string
	AllowedEmailDomains []string
}

type SSOProvider interface {
	Enabled() bool
	Descriptor() SSOProviderDescriptor
	AuthorizationURL(ctx context.Context, state, codeChallenge, nonce string) (string, error)
	ExchangeCode(ctx context.Context, code, verifier, nonce string) (SSOIdentity, error)
}

type SSOProviderFactory interface {
	Build(config SSOProviderConfig) SSOProvider
}
