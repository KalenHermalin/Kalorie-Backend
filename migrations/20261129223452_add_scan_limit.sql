-- +goose Up
-- +goose StatementBegin
ALTER TABLE users
ADD COLUMN scan_count INT NOT NULL DEFAULT 0,
ADD COLUMN scan_count_date DATE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE users
DROP COLUMN scan_count,
DROP COLUMN scan_count_date;
-- +goose StatementEnd
