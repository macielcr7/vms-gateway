package key

import "context"

// ServiceAccountSecretIssued names the marker in the Database's issuance receipt.
const ServiceAccountSecretIssued = "__service_account_secret_issued"

// Execution carries the reservation owned by this request.
type Execution struct {
	Scope      string
	Key        string
	OwnerToken string
}

type executionContextKey struct{}

// WithExecution makes an owned reservation available to the repository committing its effect.
func WithExecution(ctx context.Context, execution Execution) context.Context {
	return context.WithValue(ctx, executionContextKey{}, execution)
}

// ExecutionFromContext returns the reservation attached by the idempotency middleware.
func ExecutionFromContext(ctx context.Context) (Execution, bool) {
	execution, ok := ctx.Value(executionContextKey{}).(Execution)
	return execution, ok
}
