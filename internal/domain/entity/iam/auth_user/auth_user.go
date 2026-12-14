package authuser

type AuthUser struct {
	UserID              uint64
	RoleID              uint64
	AuthGeneration      uint64
	CondominiumID       uint64
	ForcePasswordChange bool
}
