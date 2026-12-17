-- Бронирования пользователя запрашиваются по user_id, без индекса это полный перебор таблицы.
CREATE INDEX IF NOT EXISTS idx_bookings_user_id ON bookings (user_id);
