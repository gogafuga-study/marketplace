-- +goose Up
    CREATE TABLE products(
        id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        seller_id	bigint NOT NULL REFERENCES users(id),
        category_id	bigint NOT NULL REFERENCES categories(id),
        title	text NOT NULL,
        description	text NOT NULL,
        price	bigint NOT NULL CHECK (price > 0),
        created_at	timestamptz NOT NULL DEFAULT now(),
        updated_at	timestamptz NOT NULL DEFAULT now()
    );
-- +goose Down
    DROP TABLE products;