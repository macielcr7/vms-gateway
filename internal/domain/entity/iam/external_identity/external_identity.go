package external_identity

import (
	"strings"
	"time"

	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
)

type ExternalIdentity struct {
	ID                 uint64
	IdentityProviderID uint64
	UserID             uint64
	ExternalSubject    string
	ExternalEmail      string
	ExternalName       string
	ProviderKey        string
	ProviderName       string
	UserEmail          string
	UserFullName       string
	UserStatus         iamstatus.EntityStatus
	LastLoginAt        time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (e *ExternalIdentity) Normalize() {
	// OIDC subjects are opaque. Preserve case and whitespace exactly.
	e.ExternalEmail = strings.TrimSpace(e.ExternalEmail)
	e.ExternalName = strings.TrimSpace(e.ExternalName)
}
