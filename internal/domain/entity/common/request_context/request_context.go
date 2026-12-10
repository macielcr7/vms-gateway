package requestcontext

import "strings"

type RequestContext struct {
	CorrelationID  string
	RequestID      string
	IdempotencyKey string
	SourceService  string

	UserID        uint64
	RoleID        uint64
	CondominiumID uint64
	IP            string
	UserAgent     string
}

func (r RequestContext) Normalize() RequestContext {
	r.CorrelationID = strings.TrimSpace(r.CorrelationID)
	r.RequestID = strings.TrimSpace(r.RequestID)
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)
	r.SourceService = strings.TrimSpace(r.SourceService)
	r.IP = strings.TrimSpace(r.IP)
	r.UserAgent = strings.TrimSpace(r.UserAgent)
	return r
}
