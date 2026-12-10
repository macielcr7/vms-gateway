package dvr

type DvrStatus string

const (
	DvrStatusUnspecified DvrStatus = "unspecified"
	DvrStatusActive      DvrStatus = "active"
	DvrStatusInactive    DvrStatus = "inactive"
	DvrStatusError       DvrStatus = "error"
	DvrStatusOffline     DvrStatus = "offline"
)
