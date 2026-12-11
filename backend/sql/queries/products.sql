-- name: CreateProduct :one
INSERT INTO products(seller_id, category_id, title, description, price)
VALUES ($1,$2,$3,$4,$5)
RETURNING id,seller_id, category_id, title, description, price,created_at, updated_at;

-- name: GetProductByID :one
SELECT * FROM products
WHERE id = $1;

-- name: ListProducts :many
SELECT * FROM products
WHERE (to_tsvector('russian',title || ' ' || description ) @@ plainto_tsquery('russian',sqlc.arg(search)::text) OR title ILIKE '%' || sqlc.arg(search)::text || '%' OR sqlc.arg(search)::text = '')
AND (sqlc.arg(category_id)::bigint = category_id or sqlc.arg(category_id)::bigint = 0) 
AND (sqlc.arg(min_price)::bigint = 0 OR sqlc.arg(min_price)::bigint <= price) 
AND (sqlc.arg(max_price)::bigint = 0 OR sqlc.arg(max_price)::bigint >= price) 
ORDER BY
    CASE WHEN sqlc.arg(sort)::text = 'price_asc' THEN price END ASC,
    CASE WHEN sqlc.arg(sort)::text = 'price_desc' THEN price END DESC,
    created_at DESC,
    id DESC
LIMIT $1
OFFSET $2;

-- name: UpdateProduct :one
UPDATE products
SET updated_at = now(),category_id =$3,title =$4,description= $5,price=$6
WHERE id = $1 AND seller_id = $2
RETURNING *;

-- name: DeleteProduct :execrows
DELETE FROM products
WHERE id = $1 AND seller_id = $2;

-- name: ListProductsBySeller :many
SELECT * FROM products
WHERE seller_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2
OFFSET $3;

-- name: AddFavorite :exec
INSERT INTO favorites(user_id,product_id)
VALUES ($1,$2) ON CONFLICT (user_id,product_id) DO NOTHING;

-- name: DeleteFavorite :exec
DELETE FROM favorites
WHERE user_id = $1 AND product_id = $2;

-- name: ListFavorites :many
SELECT p.* FROM favorites AS f
JOIN products AS p ON p.id = f.product_id
WHERE f.user_id = $1
ORDER BY f.created_at DESC,f.product_id DESC
LIMIT $2
OFFSET $3;
