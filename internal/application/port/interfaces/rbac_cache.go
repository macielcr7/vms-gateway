package interfaces

type RBACInvalidator interface {
	InvalidateRoles(roleIDs ...uint64)
	InvalidateAll()
}
