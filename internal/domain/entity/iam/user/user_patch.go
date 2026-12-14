package user

import "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"

type UserPatch struct {
	Username            *string
	Email               *string
	Password            *string
	PasswordSessionID   uint64
	FullName            *string
	RoleID              *uint64
	CondominiumID       *uint64
	Department          *string
	Phone               *string
	AvatarURL           *string
	Status              *status.EntityStatus
	ForcePasswordChange *bool
}
