package live_wall_layout

import "time"

type LiveWallLayout struct {
	ID             uint64
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	GridPreset     string
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
