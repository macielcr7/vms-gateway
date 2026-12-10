package activitylog

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type CreateInput struct {
	UserID       uint64
	Action       string
	ResourceType string
	ResourceID   uint64
	DetailsJSON  string
	IPAddress    string
	UserAgent    string
	SessionID    string
}

type ActivityLog struct {
	ID           uint64
	UserID       uint64
	Action       string
	ResourceType string
	ResourceID   uint64
	DetailsJSON  string
	IPAddress    string
	UserAgent    string
	SessionID    string
	CreatedAt    time.Time
}

type ListFilter struct {
	UserID uint64
	Action string
}

type Repository interface {
	Create(ctx context.Context, rctx requestcontext.RequestContext, input CreateInput) (uint64, error)
	List(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter, p pagination.Pagination) ([]ActivityLog, pagination.Meta, error)
}
