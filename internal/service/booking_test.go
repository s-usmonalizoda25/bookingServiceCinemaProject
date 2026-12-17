package service

import (
	"context"
	"errors"
	"testing"

	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/internal/models"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/pkg/errs"
	moviepb "github.com/s-usmonalizoda25/protoCinemaService/gen/movie"
	userpb "github.com/s-usmonalizoda25/protoCinemaService/gen/user"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeRepo повторяет поведение SQL-запросов настоящего репозитория.
type fakeRepo struct {
	bookings map[int64]*models.Booking
	nextID   int64
}

func newFakeRepo() *fakeRepo { return &fakeRepo{bookings: map[int64]*models.Booking{}, nextID: 1} }

func (r *fakeRepo) Create(_ context.Context, b *models.Booking) (int64, error) {
	id := r.nextID
	r.nextID++
	cp := *b
	cp.ID = id
	r.bookings[id] = &cp
	return id, nil
}

func (r *fakeRepo) GetByID(_ context.Context, id int64) (*models.Booking, error) {
	b, ok := r.bookings[id]
	if !ok {
		return nil, errs.ErrBookingNotFound
	}
	cp := *b
	return &cp, nil
}

func (r *fakeRepo) GetByUserID(_ context.Context, userID int64) ([]*models.Booking, error) {
	out := make([]*models.Booking, 0)
	for _, b := range r.bookings {
		if b.UserID == userID {
			out = append(out, b)
		}
	}
	return out, nil
}

func (r *fakeRepo) Cancel(_ context.Context, id int64) error {
	b, ok := r.bookings[id]
	if !ok {
		return errs.ErrBookingNotFound
	}
	if b.Status == models.StatusCancelled {
		return errs.ErrAlreadyCancelled
	}
	b.Status = models.StatusCancelled
	return nil
}

func (r *fakeRepo) Confirm(_ context.Context, id int64) error {
	b, ok := r.bookings[id]
	if !ok {
		return errs.ErrBookingNotFound
	}
	if b.Status == models.StatusPending {
		b.Status = models.StatusConfirmed
	}
	return nil
}

type fakeUsers struct{ err error }

func (f fakeUsers) GetUser(context.Context, int64) (*userpb.GetUserResponse, error) {
	return &userpb.GetUserResponse{}, f.err
}

type fakeMovies struct{ err error }

func (f fakeMovies) GetMovie(context.Context, int64) (*moviepb.GetMovieResponse, error) {
	return &moviepb.GetMovieResponse{}, f.err
}

func newService(repo *fakeRepo, usersErr, moviesErr error) *BookingService {
	return NewBookingService(repo, fakeUsers{usersErr}, fakeMovies{moviesErr}, zap.NewNop())
}

func TestCreateBooking(t *testing.T) {
	repo := newFakeRepo()
	b, err := newService(repo, nil, nil).CreateBooking(context.Background(), 1, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.ID == 0 || b.Status != models.StatusPending {
		t.Fatalf("unexpected booking: %+v", b)
	}
}

func TestCreateBooking_DependencyErrors(t *testing.T) {
	notFound := status.Error(codes.NotFound, "nope")
	down := status.Error(codes.Unavailable, "connection refused")

	tests := []struct {
		name               string
		usersErr, movieErr error
		want               error
		wantCode           codes.Code
	}{
		{"user not found", notFound, nil, errs.ErrUserNotFound, codes.NotFound},
		{"movie not found", nil, notFound, errs.ErrMovieNotFound, codes.NotFound},
		{"user service down is not 'user not found'", down, nil, errs.ErrDependencyFailure, codes.Unavailable},
		{"no rights", status.Error(codes.PermissionDenied, "x"), nil, errs.ErrAccessDenied, codes.PermissionDenied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newService(newFakeRepo(), tt.usersErr, tt.movieErr).CreateBooking(context.Background(), 1, 2)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if got := status.Code(errs.MapToGRPC(err)); got != tt.wantCode {
				t.Fatalf("grpc code: got %v, want %v", got, tt.wantCode)
			}
		})
	}
}

func TestCreateBooking_InvalidIDs(t *testing.T) {
	_, err := newService(newFakeRepo(), nil, nil).CreateBooking(context.Background(), 0, 2)
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestCancelBooking(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo, nil, nil)
	b, _ := svc.CreateBooking(context.Background(), 1, 2)

	if err := svc.CancelBooking(context.Background(), b.ID); err != nil {
		t.Fatalf("first cancel failed: %v", err)
	}
	if err := svc.CancelBooking(context.Background(), b.ID); !errors.Is(err, errs.ErrAlreadyCancelled) {
		t.Fatalf("second cancel: want ErrAlreadyCancelled, got %v", err)
	}
	if err := svc.CancelBooking(context.Background(), 999); !errors.Is(err, errs.ErrBookingNotFound) {
		t.Fatalf("missing booking: want ErrBookingNotFound, got %v", err)
	}
}

func TestConfirmDoesNotReviveCancelledBooking(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo, nil, nil)
	b, _ := svc.CreateBooking(context.Background(), 1, 2)
	_ = svc.CancelBooking(context.Background(), b.ID)

	// Событие из очереди пришло позже отмены.
	if err := svc.ConfirmBooking(context.Background(), b.ID); err != nil {
		t.Fatalf("late confirm must not fail: %v", err)
	}
	got, _ := svc.GetBooking(context.Background(), b.ID)
	if got.Status != models.StatusCancelled {
		t.Fatalf("cancelled booking was confirmed: status %d", got.Status)
	}
}

func TestGetBooking_NotFound(t *testing.T) {
	_, err := newService(newFakeRepo(), nil, nil).GetBooking(context.Background(), 5)
	if status.Code(errs.MapToGRPC(err)) != codes.NotFound {
		t.Fatalf("want NotFound, got %v", err)
	}
}
