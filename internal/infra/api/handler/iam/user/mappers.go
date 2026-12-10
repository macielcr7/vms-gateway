package user

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIUser(u user.User) openapi.User {
	out := openapi.User{
		Id:       int64(u.ID),
		Username: u.Username,
		Email:    openapi_types.Email(u.Email),
		FullName: u.FullName,
		RoleId:   int64(u.RoleID),
		Status:   openapi.UserStatus(u.Status),
	}
	if u.CondominiumID != 0 {
		value := int64(u.CondominiumID)
		out.CondominiumId = &value
	}
	out.Department = shared.StringPtrIfNonEmpty(u.Department)
	out.Phone = shared.StringPtrIfNonEmpty(u.Phone)
	out.AvatarUrl = shared.StringPtrIfNonEmpty(u.AvatarURL)
	out.ForcePasswordChange = shared.BoolPtrIfTrue(u.ForcePasswordChange)
	out.LastLogin = shared.TimePtrIfNonZero(u.LastLogin)
	out.PasswordChangedAt = shared.TimePtrIfNonZero(u.PasswordChangedAt)
	out.CreatedAt = shared.TimePtrIfNonZero(u.CreatedAt)
	out.UpdatedAt = shared.TimePtrIfNonZero(u.UpdatedAt)
	return out
}
