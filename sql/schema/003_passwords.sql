-- +goose Up
ALTER TABLE users
ADD hashed_password TEXT NOT NULL DEFAULT 'Unset';



-- +goose Down
ALTER TABLE users
REMOVE hashed_password;
