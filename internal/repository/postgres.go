package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/internal/models"
	"github.com/s-usmonalizoda25/bookingServiceCinemaProject/pkg/errs"
)

type bookingRepo struct {
	db *pgxpool.Pool
}

func NewBookingRepository(db *pgxpool.Pool) BookingRepository {
	return &bookingRepo{db: db}
}

func (r *bookingRepo) Create(ctx context.Context, b *models.Booking) (int64, error) {
	const query = `INSERT INTO bookings (user_id, movie_id, status) VALUES ($1, $2, $3) RETURNING id`
	var id int64
	if err := r.db.QueryRow(ctx, query, b.UserID, b.MovieID, b.Status).Scan(&id); err != nil {
		return 0, fmt.Errorf("insert booking: %w", err)
	}
	return id, nil
}

func (r *bookingRepo) GetByID(ctx context.Context, id int64) (*models.Booking, error) {
	const query = `SELECT id, user_id, movie_id, status, created_at, updated_at FROM bookings WHERE id = $1`
	b := &models.Booking{}
	err := r.db.QueryRow(ctx, query, id).Scan(&b.ID, &b.UserID, &b.MovieID, &b.Status, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.ErrBookingNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("select booking: %w", err)
	}
	return b, nil
}

func (r *bookingRepo) GetByUserID(ctx context.Context, userID int64) ([]*models.Booking, error) {
	const query = `SELECT id, user_id, movie_id, status, created_at, updated_at
                   FROM bookings WHERE user_id = $1 ORDER BY created_at DESC`
	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("select bookings: %w", err)
	}
	defer rows.Close()

	bookings := make([]*models.Booking, 0)
	for rows.Next() {
		b := &models.Booking{}
		if err := rows.Scan(&b.ID, &b.UserID, &b.MovieID, &b.Status, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan booking: %w", err)
		}
		bookings = append(bookings, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate bookings: %w", err)
	}
	return bookings, nil
}

// Cancel отменяет бронь, если она ещё не отменена. Условие в WHERE делает
// проверку и изменение одной атомарной операцией.
func (r *bookingRepo) Cancel(ctx context.Context, id int64) error {
	const query = `UPDATE bookings SET status = $2, updated_at = NOW() WHERE id = $1 AND status <> $2`
	tag, err := r.db.Exec(ctx, query, id, models.StatusCancelled)
	if err != nil {
		return fmt.Errorf("cancel booking: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.explainNoRows(ctx, id, errs.ErrAlreadyCancelled)
	}
	return nil
}

// Confirm подтверждает только ожидающую бронь: если пользователь успел отменить
// бронь до того, как пришло событие из очереди, подтверждать её нельзя.
func (r *bookingRepo) Confirm(ctx context.Context, id int64) error {
	const query = `UPDATE bookings SET status = $2, updated_at = NOW() WHERE id = $1 AND status = $3`
	tag, err := r.db.Exec(ctx, query, id, models.StatusConfirmed, models.StatusPending)
	if err != nil {
		return fmt.Errorf("confirm booking: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.explainNoRows(ctx, id, nil)
	}
	return nil
}

// explainNoRows различает «брони нет» и «бронь в неподходящем статусе».
func (r *bookingRepo) explainNoRows(ctx context.Context, id int64, wrongStatusErr error) error {
	if _, err := r.GetByID(ctx, id); err != nil {
		return err
	}
	return wrongStatusErr
}
