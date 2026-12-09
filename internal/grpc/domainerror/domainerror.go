package domainerror

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
)

func Map(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok && status.Code(err) != codes.Unknown {
		return err
	}
	code, msg := classify(err)
	return status.Error(code, msg)
}

func classify(err error) (codes.Code, string) {
	var verr domain.ValidationError
	switch {
	case errors.As(err, &verr):
		if verr.Field != "" && verr.Reason != "" {
			return codes.InvalidArgument, verr.Field + ": " + verr.Reason
		}
		if verr.Reason != "" {
			return codes.InvalidArgument, verr.Reason
		}
		return codes.InvalidArgument, "invalid argument"
	case errors.Is(err, domain.ErrTripNotFound):
		return codes.NotFound, "trip not found"
	case errors.Is(err, domain.ErrTripCompleted):
		return codes.FailedPrecondition, "trip already completed"
	case errors.Is(err, domain.ErrDriverBusy):
		return codes.AlreadyExists, "driver already has an active trip"
	default:
		return codes.Internal, "internal error"
	}
}
