package session

import "time"

type Session struct {
	SessionID           uint64
	UserID              uint64
	RoleID              uint64
	CondominiumID       uint64
	IsActive            bool
	ForcePasswordChange bool
	ExpiresAt           time.Time
}

const serviceAccountSessionMask uint64 = 1 << 63

// ServiceAccountSessionID encodes a service account ID in the session ID space.
func ServiceAccountSessionID(accountID uint64) uint64 {
	if accountID == 0 {
		return 0
	}
	return serviceAccountSessionMask | accountID
}

// ServiceAccountID returns the account ID of a service account session, or zero.
func (s Session) ServiceAccountID() uint64 {
	if s.UserID != 0 || s.SessionID&serviceAccountSessionMask == 0 {
		return 0
	}
	return s.SessionID &^ serviceAccountSessionMask
}
