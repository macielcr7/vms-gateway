package ssooidc

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

type Registry struct {
	mu           sync.Mutex
	items        map[string]cachedProvider
	trustedHosts []string
}

type cachedProvider struct {
	fingerprint string
	provider    interfaces.SSOProvider
}

func NewRegistry(trustedHosts ...string) *Registry {
	return &Registry{items: make(map[string]cachedProvider), trustedHosts: append([]string(nil), trustedHosts...)}
}

func (r *Registry) Build(config interfaces.SSOProviderConfig) interfaces.SSOProvider {
	if r == nil {
		return New(toConfig(config, nil))
	}

	key := strings.TrimSpace(config.ID)
	if key == "" {
		return New(toConfig(config, r.trustedHosts))
	}

	fingerprint := providerFingerprint(config)

	r.mu.Lock()
	defer r.mu.Unlock()

	if cached, ok := r.items[key]; ok && cached.fingerprint == fingerprint {
		return cached.provider
	}

	provider := New(toConfig(config, r.trustedHosts))
	r.items[key] = cachedProvider{
		fingerprint: fingerprint,
		provider:    provider,
	}
	return provider
}

func toConfig(config interfaces.SSOProviderConfig, trustedHosts []string) Config {
	return Config{
		Enabled:      true,
		ProviderID:   config.ID,
		ProviderName: config.Name,
		IssuerURL:    config.IssuerURL,
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		RedirectURL:  config.RedirectURL,
		Scopes:       config.Scopes,
		TrustedHosts: trustedHosts,
	}
}

func providerFingerprint(config interfaces.SSOProviderConfig) string {
	h := sha256.New()
	_, _ = h.Write([]byte(strings.TrimSpace(config.ID)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(config.Name)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(config.Type)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(config.IssuerURL)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(config.ClientID)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(config.ClientSecret)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(config.RedirectURL)))
	for _, scope := range config.Scopes {
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(strings.TrimSpace(scope)))
	}
	return hex.EncodeToString(h.Sum(nil))
}
