-- +goose Up
-- +goose StatementBegin
ALTER TABLE users
ADD COLUMN premium_expires_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE users
DROP COLUMN premium_expires_at;
-- +goose StatementEnd
