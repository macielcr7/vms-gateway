package shared

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

// ReplayResource checks current access using the scoped lookup for a route target.
func ReplayResource[T any](id int64, lookup func(context.Context, requestcontext.RequestContext, uint64) (T, error)) middleware.IdempotencyPolicy {
	return middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		return CheckReplayResource(r, uint64(id), lookup)
	}}
}

// ReplayDeletedResource permits the empty success response after a scoped delete removed its target.
func ReplayDeletedResource[T any](id int64, lookup func(context.Context, requestcontext.RequestContext, uint64) (T, error)) middleware.IdempotencyPolicy {
	return middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		_, err := lookup(r.Context(), middleware.RequestContext(r), uint64(id))
		if len(body) == 0 && errors.Is(err, interfaces.ErrNotFound) {
			return nil
		}
		return middleware.MapError(err)
	}}
}

// ReplayCreatedResource checks current access to a resource created by a collection command.
func ReplayCreatedResource[T any](lookup func(context.Context, requestcontext.RequestContext, uint64) (T, error)) middleware.IdempotencyPolicy {
	return middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		id, httpErr := CachedResourceID(body)
		if httpErr != nil {
			return httpErr
		}
		return CheckReplayResource(r, id, lookup)
	}}
}

// CheckReplayResource performs a read-only lookup with the authenticated request context.
func CheckReplayResource[T any](r *http.Request, id uint64, lookup func(context.Context, requestcontext.RequestContext, uint64) (T, error)) *middleware.HTTPError {
	_, err := lookup(r.Context(), middleware.RequestContext(r), id)
	return middleware.MapError(err)
}

// CachedResourceID extracts the resource ID from a cached data envelope.
func CachedResourceID(body json.RawMessage) (uint64, *middleware.HTTPError) {
	var response struct {
		Data struct {
			ID uint64 `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.Data.ID == 0 {
		return 0, &middleware.HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "cached resource is unavailable"}
	}
	return response.Data.ID, nil
}
