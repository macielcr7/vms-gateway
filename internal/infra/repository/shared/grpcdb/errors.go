package grpcdb

import (
	"errors"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func MapGRPCError(err error) error {
	if err == nil {
		return nil
	}

	st, ok := status.FromError(err)
	if !ok {
		return interfaces.ErrUnavailable
	}

	switch st.Code() {
	case codes.NotFound:
		return interfaces.ErrNotFound
	case codes.InvalidArgument:
		return interfaces.ErrInvalidArgument
	case codes.AlreadyExists:
		return interfaces.ErrAlreadyExists
	case codes.FailedPrecondition, codes.Aborted:
		return interfaces.ErrConflict
	case codes.Unauthenticated:
		return interfaces.ErrUnauthorized
	case codes.PermissionDenied:
		return interfaces.ErrForbidden
	case codes.Unimplemented:
		return interfaces.ErrNotImplemented
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
		return interfaces.ErrUnavailable
	default:
		return errors.New(st.Message())
	}
}
