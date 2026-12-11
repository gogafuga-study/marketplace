-- +goose Up
CREATE INDEX products_search_idx
ON products
USING gin(to_tsvector('russian', title || ' ' || description));

-- +goose Down
DROP INDEX products_search_idx;
