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
	UserID       uint64
	Action       string
	CreatedSince time.Time
}

// Cursor identifies the last record of a page by creation time and log ID.
type Cursor struct {
	CreatedAt time.Time
	LogID     uint64
}

// PageRepository reads older activity logs without calculating a total.
type PageRepository interface {
	ListPage(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter, before *Cursor) ([]ActivityLog, *Cursor, error)
}

type Repository interface {
	Create(ctx context.Context, rctx requestcontext.RequestContext, input CreateInput) (uint64, error)
	List(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter, p pagination.Pagination) ([]ActivityLog, pagination.Meta, error)
}
