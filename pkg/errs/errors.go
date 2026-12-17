package errs

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrInvalidInput      = errors.New("invalid input")
	ErrBookingNotFound   = errors.New("booking not found")
	ErrUserNotFound      = errors.New("user not found")
	ErrMovieNotFound     = errors.New("movie not found")
	ErrAccessDenied      = errors.New("access denied")
	ErrAlreadyCancelled  = errors.New("booking is already cancelled")
	ErrDependencyFailure = errors.New("dependent service is unavailable")
	ErrInternalServer    = errors.New("internal server error")
)

const (
	MsgFailedCreate         = "failed to create booking"
	MsgFailedGet            = "failed to get booking"
	MsgFailedGetUserBooking = "failed to get user booking"
	MsgFailedCancel         = "failed to cancel booking"
	MsgFailedConfirm        = "failed to confirm booking"
)

// MapToGRPC переводит ошибки сервиса в gRPC-статусы. Раньше ошибки уходили клиенту
// «как есть», и шлюз получал код Unknown — то есть 500 даже на «фильм не найден».
func MapToGRPC(err error) error {
	switch {
	case errors.Is(err, ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrBookingNotFound):
		return status.Error(codes.NotFound, ErrBookingNotFound.Error())
	case errors.Is(err, ErrUserNotFound):
		return status.Error(codes.NotFound, ErrUserNotFound.Error())
	case errors.Is(err, ErrMovieNotFound):
		return status.Error(codes.NotFound, ErrMovieNotFound.Error())
	case errors.Is(err, ErrAccessDenied):
		return status.Error(codes.PermissionDenied, ErrAccessDenied.Error())
	case errors.Is(err, ErrAlreadyCancelled):
		return status.Error(codes.FailedPrecondition, ErrAlreadyCancelled.Error())
	case errors.Is(err, ErrDependencyFailure):
		return status.Error(codes.Unavailable, ErrDependencyFailure.Error())
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
