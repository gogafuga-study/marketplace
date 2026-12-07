-- +goose Up
    CREATE TABLE product_images(
        id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
        object_key text NOT NULL UNIQUE,
        content_type text NOT NULL,
        size_bytes bigint NOT NULL CHECK (size_bytes > 0),
        created_at timestamptz NOT NULL DEFAULT now()
    );

-- +goose Down
    DROP TABLE product_images;