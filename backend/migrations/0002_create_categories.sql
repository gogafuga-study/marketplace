-- +goose Up
    CREATE TABLE categories(
        id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        name text NOT NULL UNIQUE
    );
-- +goose Down
    DROP TABLE categories;