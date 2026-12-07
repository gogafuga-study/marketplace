-- +goose Up
    CREATE TABLE favorites(
        user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
        created_at timestamptz NOT NULL DEFAULT now(),
        PRIMARY KEY (user_id, product_id)
    );

-- +goose Down
    DROP TABLE favorites;