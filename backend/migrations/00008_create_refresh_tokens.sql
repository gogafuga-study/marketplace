-- +goose Up
CREATE TABLE refresh_tokens(
     id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
     user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
     token_hash text NOT NULL UNIQUE,
     expires_at timestamptz NOT NULL,
     created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE refresh_tokens;