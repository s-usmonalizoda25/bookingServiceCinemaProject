package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/internal/gateway/movie"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/internal/gateway/user"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/internal/models"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/internal/repository"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/pkg/errs"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type BookingService struct {
	repo         repository.BookingRepository
	userGateway  user.UserGateway
	movieGateway movie.MovieGateway
	log          *zap.Logger
}

func NewBookingService(
	repo repository.BookingRepository,
	userGw user.UserGateway,
	movieGw movie.MovieGateway,
	log *zap.Logger,
) *BookingService {
	return &BookingService{
		repo:         repo,
		userGateway:  userGw,
		movieGateway: movieGw,
		log:          log,
	}
}

// fromDependency переводит ошибку другого сервиса в нашу. Раньше любая ошибка
// (даже «сервис недоступен») превращалась в «user not found».
func fromDependency(err error, notFound error) error {
	switch status.Code(err) {
	case codes.NotFound:
		return notFound
	case codes.PermissionDenied, codes.Unauthenticated:
		return errs.ErrAccessDenied
	default:
		return fmt.Errorf("%w: %v", errs.ErrDependencyFailure, err)
	}
}

// internal логирует сбой и прячет детали. Ошибки, которые мы сами объявили в errs,
// пропускаем как есть — они понятны клиенту.
func (s *BookingService) internal(msg string, err error, fields ...zap.Field) error {
	for _, known := range []error{errs.ErrBookingNotFound, errs.ErrAlreadyCancelled} {
		if errors.Is(err, known) {
			return err
		}
	}
	s.log.Error(msg, append(fields, zap.Error(err))...)
	return fmt.Errorf("%w: %v", errs.ErrInternalServer, err)
}

func (s *BookingService) CreateBooking(ctx context.Context, userID, movieID int64) (*models.Booking, error) {
	if userID <= 0 || movieID <= 0 {
		return nil, fmt.Errorf("%w: user_id and movie_id must be positive", errs.ErrInvalidInput)
	}

	if _, err := s.userGateway.GetUser(ctx, userID); err != nil {
		s.log.Warn("user validation failed", zap.Int64("userID", userID), zap.Error(err))
		return nil, fromDependency(err, errs.ErrUserNotFound)
	}

	if _, err := s.movieGateway.GetMovie(ctx, movieID); err != nil {
		s.log.Warn("movie validation failed", zap.Int64("movieID", movieID), zap.Error(err))
		return nil, fromDependency(err, errs.ErrMovieNotFound)
	}

	booking := &models.Booking{
		UserID:  userID,
		MovieID: movieID,
		Status:  models.StatusPending,
	}

	id, err := s.repo.Create(ctx, booking)
	if err != nil {
		return nil, s.internal(errs.MsgFailedCreate, err)
	}
	booking.ID = id

	return booking, nil
}

func (s *BookingService) GetBooking(ctx context.Context, id int64) (*models.Booking, error) {
	b, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, s.internal(errs.MsgFailedGet, err, zap.Int64("id", id))
	}
	return b, nil
}

func (s *BookingService) GetUserBookings(ctx context.Context, userID int64) ([]*models.Booking, error) {
	bookings, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, s.internal(errs.MsgFailedGetUserBooking, err, zap.Int64("userID", userID))
	}
	return bookings, nil
}

func (s *BookingService) CancelBooking(ctx context.Context, id int64) error {
	if err := s.repo.Cancel(ctx, id); err != nil {
		return s.internal(errs.MsgFailedCancel, err, zap.Int64("id", id))
	}
	s.log.Info("booking cancelled", zap.Int64("id", id))
	return nil
}

// ConfirmBooking вызывается из очереди. Повторное событие или событие для уже
// отменённой брони не считается ошибкой — иначе сообщение будет теряться через Nack.
func (s *BookingService) ConfirmBooking(ctx context.Context, id int64) error {
	if err := s.repo.Confirm(ctx, id); err != nil {
		return s.internal(errs.MsgFailedConfirm, err, zap.Int64("id", id))
	}
	s.log.Info("booking confirmed", zap.Int64("id", id))
	return nil
}
