package shared

import (
	"fmt"

	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

// ValidateBatchItemCount enforces the public batch item limit before translation.
func ValidateBatchItemCount(field string, count int) *middleware.HTTPError {
	if count < 1 || count > vmsops.MaxBatchItems {
		return ValidationFailed([]ValidationDetail{{Field: field, Message: fmt.Sprintf("must contain between 1 and %d items", vmsops.MaxBatchItems)}})
	}
	return nil
}
