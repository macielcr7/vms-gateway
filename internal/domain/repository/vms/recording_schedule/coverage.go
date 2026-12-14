package recording_schedule

import (
	"context"
	"encoding/base64"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type CoverageFilter struct {
	From, To                       time.Time
	CondominiumID, DvrID, CameraID uint64
	PageSize                       uint32
	PageToken                      string
}

const MaxCoveragePageSize = 500

// ValidCoveragePageToken checks only the wire encoding, leaving the token opaque.
func ValidCoveragePageToken(token string) bool {
	if len(token) == 0 || len(token) > 256 {
		return false
	}
	for _, ch := range token {
		if !('A' <= ch && ch <= 'Z') && !('a' <= ch && ch <= 'z') && !('0' <= ch && ch <= '9') && ch != '-' && ch != '_' {
			return false
		}
	}
	_, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil
}

type Gap struct{ Start, End time.Time }

type Observation struct {
	ScheduleID, CondominiumID, DvrID, CameraID  uint64
	CondominiumName, DvrName, CameraName, State string
	Start, End                                  time.Time
	ObservedAt                                  *time.Time
	RecoveryReason                              string
	RecoveryCheckedAt, RecoveryNextAt           *time.Time
	Gaps                                        []Gap
}

type CoverageReport struct {
	Items         []Observation
	Truncated     bool
	NextPageToken string
}

type CoverageReader interface {
	ListCoverage(context.Context, requestcontext.RequestContext, CoverageFilter) (CoverageReport, error)
}
