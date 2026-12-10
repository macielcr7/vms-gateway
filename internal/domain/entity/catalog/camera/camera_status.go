package camera

type CameraStatus string

const (
	CameraStatusUnspecified CameraStatus = "unspecified"
	CameraStatusActive      CameraStatus = "active"
	CameraStatusInactive    CameraStatus = "inactive"
	CameraStatusError       CameraStatus = "error"
	CameraStatusOffline     CameraStatus = "offline"
)
