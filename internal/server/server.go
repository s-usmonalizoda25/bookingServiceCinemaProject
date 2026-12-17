package server

import (
	"context"

	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/internal/models"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/internal/service"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/pkg/errs"
	pb "github.com/s-usmonalizoda25/protoCinemaService/gen/booking"
	"go.uber.org/zap"
)

type Server struct {
	pb.UnimplementedBookingServiceServer
	log *zap.Logger
	svc *service.BookingService
}

func New(log *zap.Logger, svc *service.BookingService) *Server {
	return &Server{
		log: log,
		svc: svc,
	}
}

func (s *Server) CreateBooking(ctx context.Context, req *pb.CreateBookingRequest) (*pb.CreateBookingResponse, error) {
	booking, err := s.svc.CreateBooking(ctx, req.UserId, req.MovieId)
	if err != nil {
		return nil, errs.MapToGRPC(err)
	}

	return &pb.CreateBookingResponse{
		Booking: toPB(booking),
	}, nil
}

func (s *Server) GetBooking(ctx context.Context, req *pb.GetBookingRequest) (*pb.GetBookingResponse, error) {
	b, err := s.svc.GetBooking(ctx, req.Id)
	if err != nil {
		return nil, errs.MapToGRPC(err)
	}

	return &pb.GetBookingResponse{
		Booking: toPB(b),
	}, nil
}

func (s *Server) GetUserBookings(ctx context.Context, req *pb.GetUserBookingsRequest) (*pb.GetUserBookingsResponse, error) {
	bookings, err := s.svc.GetUserBookings(ctx, req.UserId)
	if err != nil {
		return nil, errs.MapToGRPC(err)
	}

	pbBookings := make([]*pb.Booking, 0, len(bookings))
	for _, b := range bookings {
		pbBookings = append(pbBookings, toPB(b))
	}

	return &pb.GetUserBookingsResponse{Bookings: pbBookings}, nil
}

func (s *Server) CancelBooking(ctx context.Context, req *pb.CancelBookingRequest) (*pb.CancelBookingResponse, error) {
	if err := s.svc.CancelBooking(ctx, req.Id); err != nil {
		return nil, errs.MapToGRPC(err)
	}

	return &pb.CancelBookingResponse{Success: true}, nil
}

func toPB(b *models.Booking) *pb.Booking {
	return &pb.Booking{
		Id:      b.ID,
		UserId:  b.UserID,
		MovieId: b.MovieID,
		Status:  pb.BookingStatus(b.Status),
	}
}
