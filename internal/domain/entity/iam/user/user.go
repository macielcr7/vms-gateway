package user

import (
	"errors"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

type User struct {
	ID                  uint64
	Username            string `valid:"required,stringlength(1|50)"`
	Email               string `valid:"required,email,stringlength(1|100)"`
	FullName            string `valid:"required,stringlength(1|100)"`
	RoleID              uint64 `valid:"required"`
	CondominiumID       uint64
	Department          string              `valid:"stringlength(0|100)"`
	Phone               string              `valid:"stringlength(0|20)"`
	AvatarURL           string              `valid:"stringlength(0|255)"`
	Status              status.EntityStatus `valid:"in(active|inactive)"`
	LastLogin           time.Time
	PasswordChangedAt   time.Time
	AuthGeneration      uint64 `json:"-"`
	ForcePasswordChange bool
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func NewUser(username, email, fullName string, roleID uint64) (*User, error) {
	u := &User{
		Username: username,
		Email:    email,
		FullName: fullName,
		RoleID:   roleID,
		Status:   status.EntityStatusActive,
	}
	if err := u.Validate(); err != nil {
		return nil, err
	}
	return u, nil
}

func (u *User) normalize() {
	u.Username = strings.TrimSpace(u.Username)
	u.Email = strings.TrimSpace(u.Email)
	u.FullName = strings.TrimSpace(u.FullName)
	u.Department = strings.TrimSpace(u.Department)
	u.Phone = strings.TrimSpace(u.Phone)
	u.AvatarURL = strings.TrimSpace(u.AvatarURL)

	s := strings.ToLower(strings.TrimSpace(string(u.Status)))
	u.Status = status.EntityStatus(s)
	if u.Status == "" || u.Status == status.EntityStatusUnspecified {
		u.Status = status.EntityStatusActive
	}
}

func (u *User) Validate() error {
	if u == nil {
		return errors.New("user is nil")
	}
	u.normalize()
	if err := (validation.Govalidator{}).ValidateStruct(u); err != nil {
		return err
	}
	return nil
}
