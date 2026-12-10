package status

type EntityStatus string

const (
	EntityStatusUnspecified EntityStatus = "unspecified"
	EntityStatusActive      EntityStatus = "active"
	EntityStatusInactive    EntityStatus = "inactive"
)
