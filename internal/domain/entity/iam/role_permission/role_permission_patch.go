package rolepermission

type RolePermissionPatch struct {
	RoleID       *uint64
	PermissionID *uint64
	GrantedBy    *uint64
}
